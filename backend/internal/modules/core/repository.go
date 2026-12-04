package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
)

var (
	ErrUserNotFound     = errors.New("user not found")
	ErrInvalidDivision  = errors.New("invalid division code")
	ErrDuplicateScope   = errors.New("duplicate division and area scope")
)

type userRecord struct {
	ID                  string
	EmployeeID          string
	Username            string
	FullName            string
	Email               string
	PasswordHash        string
	Role                domain.Role
	IsActive            bool
	FailedLoginAttempts int
	LockedUntil         *time.Time
	LastLoginAt         *time.Time
	Scopes              []AuthScope
}

func (u userRecord) toAuthUser() AuthUser {
	scopes := make([]AuthScope, len(u.Scopes))
	copy(scopes, u.Scopes)
	return AuthUser{
		ID:          u.ID,
		EmployeeID:  u.EmployeeID,
		Username:    u.Username,
		FullName:    u.FullName,
		Email:       u.Email,
		Role:        u.Role,
		IsActive:    u.IsActive,
		Scopes:      scopes,
		LastLoginAt: formatWIBPtr(u.LastLoginAt),
	}
}

type loginLogFilter struct {
	Succeeded *bool
	Search    string
	Limit     int
}

type userFilter struct {
	Role     string
	Division string
	Search   string
}

type coreRepository interface {
	FindUserByIdentifier(ctx context.Context, identifier string) (*userRecord, error)
	FindUserByID(ctx context.Context, id string) (*userRecord, error)
	ListUsers(ctx context.Context, filter userFilter) ([]AuthUser, error)
	RecordFailedAttempt(ctx context.Context, userID string, maxAttempts int, lockoutDuration time.Duration, now time.Time) (attempts int, lockedUntil *time.Time, err error)
	RecordLoginSuccess(ctx context.Context, userID string, now time.Time) error
	ReplaceUserScopes(ctx context.Context, userID string, inputs []ScopeInput) (before []AuthScope, after []AuthScope, err error)
	InsertLoginLog(ctx context.Context, userID *string, usernameInput string, succeeded bool, failureReason, ipAddress, userAgent string, occurredAt time.Time) error
	ListLoginLogs(ctx context.Context, filter loginLogFilter) ([]LoginLogItem, int, error)
}

func newCoreRepository(store *database.Store) coreRepository {
	if store != nil && store.DB != nil {
		return &postgresCoreRepo{db: store.DB}
	}
	return newMemoryCoreRepo()
}

// ============================================================================
// In-Memory Pilot Repository (Thread-safe fallback when DB is unavailable)
// ============================================================================

type divisionMeta struct {
	ID          string
	Code        domain.DivisionCode
	Name        string
	Description string
}

type areaMeta struct {
	Code string
	Name string
}

var pilotDivisions = []divisionMeta{
	{ID: "div-0001-mtc", Code: domain.DivisionMaintenance, Name: "Maintenance", Description: "Pemeliharaan, perbaikan, dan pemeriksaan mesin/peralatan produksi"},
	{ID: "div-0002-utl", Code: domain.DivisionUtility, Name: "Utility", Description: "Pemeliharaan dan pemeriksaan peralatan serta sistem penunjang operasional"},
	{ID: "div-0003-bld", Code: domain.DivisionBuilding, Name: "Building Maintenance", Description: "Pemeliharaan, perbaikan, dan pemeriksaan fasilitas/sarana bangunan"},
	{ID: "div-0004-sp", Code: domain.DivisionSparePart, Name: "Spare Part", Description: "Pengelolaan informasi material, kebutuhan, persediaan, dan referensi penggunaan spare part"},
}

var pilotAreas = map[string]areaMeta{
	"SITE-PLG":   {Code: "SITE-PLG", Name: "Site Pulogadung (Seluruh Area)"},
	"PROD-SOLID": {Code: "PROD-SOLID", Name: "Area Produksi Solid & Sachet"},
	"PROD-LIQ":   {Code: "PROD-LIQ", Name: "Area Produksi Liquid & Mix"},
	"UTIL-HVAC":  {Code: "UTIL-HVAC", Name: "Utility HVAC, Chiller & Purified Water"},
	"BLDG-WH":    {Code: "BLDG-WH", Name: "Fasilitas Bangunan & Gudang"},
	"SP-STORE":   {Code: "SP-STORE", Name: "Gudang Spare Part Engineering"},
}

func divisionNameByCode(code domain.DivisionCode) (string, bool) {
	for _, d := range pilotDivisions {
		if d.Code == code {
			return d.Name, true
		}
	}
	return "", false
}

func areaNameByCode(code string) *string {
	c := strings.ToUpper(strings.TrimSpace(code))
	if c == "" {
		return nil
	}
	if a, ok := pilotAreas[c]; ok {
		return strPtr(a.Name)
	}
	return strPtr(c)
}

type memoryCoreRepo struct {
	mu          sync.RWMutex
	users       map[string]*userRecord
	loginLogs   []LoginLogItem
	nextLogID   int64
	nextScopeID int64
}

func newMemoryCoreRepo() *memoryCoreRepo {
	// Default pilot password for local development and unit tests: "Password123!"
	defaultHash, err := HashPassword("Password123!")
	if err != nil {
		panic("failed to hash pilot password: " + err.Error())
	}

	now := nowWIB()
	last1 := now.Add(-20 * time.Minute)
	last2 := now.Add(-1 * time.Hour)
	last3 := now.Add(-3 * time.Hour)

	r := &memoryCoreRepo{
		users:       make(map[string]*userRecord),
		loginLogs:   make([]LoginLogItem, 0, 32),
		nextLogID:   100,
		nextScopeID: 200,
	}

	seeds := []*userRecord{
		{
			ID:           "11111111-1111-4111-8111-111111111101",
			EmployeeID:   "BT-IT-001",
			Username:     "gifari.it",
			FullName:     "Gifari Madia",
			Email:        "gifari.madia@bintangtoedjoe.com",
			PasswordHash: defaultHash,
			Role:         domain.RoleAdministrator,
			IsActive:     true,
			LastLoginAt:  &last1,
			Scopes: []AuthScope{
				{ID: "sc-101", DivisionCode: domain.DivisionMaintenance, DivisionName: "Maintenance", AreaCode: strPtr("SITE-PLG"), AreaName: strPtr("Site Pulogadung (Seluruh Area)"), CanApprove: true, CanVerify: true, CanExport: true},
				{ID: "sc-102", DivisionCode: domain.DivisionUtility, DivisionName: "Utility", AreaCode: strPtr("SITE-PLG"), AreaName: strPtr("Site Pulogadung (Seluruh Area)"), CanApprove: true, CanVerify: true, CanExport: true},
				{ID: "sc-103", DivisionCode: domain.DivisionBuilding, DivisionName: "Building Maintenance", AreaCode: strPtr("SITE-PLG"), AreaName: strPtr("Site Pulogadung (Seluruh Area)"), CanApprove: true, CanVerify: true, CanExport: true},
				{ID: "sc-104", DivisionCode: domain.DivisionSparePart, DivisionName: "Spare Part", AreaCode: strPtr("SITE-PLG"), AreaName: strPtr("Site Pulogadung (Seluruh Area)"), CanApprove: true, CanVerify: true, CanExport: true},
			},
		},
		{
			ID:           "11111111-1111-4111-8111-111111111102",
			EmployeeID:   "BT-MTC-002",
			Username:     "budi.spv",
			FullName:     "Budi Santoso",
			Email:        "budi.santoso@bintangtoedjoe.com",
			PasswordHash: defaultHash,
			Role:         domain.RoleSupervisor,
			IsActive:     true,
			LastLoginAt:  &last2,
			Scopes: []AuthScope{
				{ID: "sc-105", DivisionCode: domain.DivisionMaintenance, DivisionName: "Maintenance", AreaCode: strPtr("PROD-SOLID"), AreaName: strPtr("Area Produksi Solid & Sachet"), CanApprove: true, CanVerify: true, CanExport: true},
			},
		},
		{
			ID:           "11111111-1111-4111-8111-111111111103",
			EmployeeID:   "BT-MTC-003",
			Username:     "andi.tek",
			FullName:     "Andi Pratama",
			Email:        "andi.pratama@bintangtoedjoe.com",
			PasswordHash: defaultHash,
			Role:         domain.RoleTechnician,
			IsActive:     true,
			LastLoginAt:  &last3,
			Scopes: []AuthScope{
				{ID: "sc-106", DivisionCode: domain.DivisionMaintenance, DivisionName: "Maintenance", AreaCode: strPtr("PROD-SOLID"), AreaName: strPtr("Area Produksi Solid & Sachet"), CanApprove: false, CanVerify: false, CanExport: false},
			},
		},
		{
			ID:           "11111111-1111-4111-8111-111111111104",
			EmployeeID:   "BT-ENG-004",
			Username:     "rainer.mgr",
			FullName:     "Rainer Wijaya",
			Email:        "rainer.wijaya@bintangtoedjoe.com",
			PasswordHash: defaultHash,
			Role:         domain.RoleManager,
			IsActive:     true,
			LastLoginAt:  &last2,
			Scopes: []AuthScope{
				{ID: "sc-107", DivisionCode: domain.DivisionMaintenance, DivisionName: "Maintenance", AreaCode: strPtr("SITE-PLG"), AreaName: strPtr("Site Pulogadung (Seluruh Area)"), CanApprove: true, CanVerify: true, CanExport: true},
				{ID: "sc-108", DivisionCode: domain.DivisionUtility, DivisionName: "Utility", AreaCode: strPtr("UTIL-HVAC"), AreaName: strPtr("Utility HVAC, Chiller & Purified Water"), CanApprove: true, CanVerify: true, CanExport: true},
			},
		},
		{
			ID:           "11111111-1111-4111-8111-111111111105",
			EmployeeID:   "BT-UTL-005",
			Username:     "lovi.ins",
			FullName:     "Lovi Elektro",
			Email:        "lovi.elec@bintangtoedjoe.com",
			PasswordHash: defaultHash,
			Role:         domain.RoleInspector,
			IsActive:     true,
			LastLoginAt:  &last3,
			Scopes: []AuthScope{
				{ID: "sc-109", DivisionCode: domain.DivisionUtility, DivisionName: "Utility", AreaCode: strPtr("UTIL-HVAC"), AreaName: strPtr("Utility HVAC, Chiller & Purified Water"), CanApprove: false, CanVerify: false, CanExport: true},
				{ID: "sc-110", DivisionCode: domain.DivisionBuilding, DivisionName: "Building Maintenance", AreaCode: strPtr("BLDG-WH"), AreaName: strPtr("Fasilitas Bangunan & Gudang"), CanApprove: false, CanVerify: false, CanExport: true},
			},
		},
		{
			ID:           "11111111-1111-4111-8111-111111111106",
			EmployeeID:   "BT-SP-006",
			Username:     "siti.sp",
			FullName:     "Siti Rahma",
			Email:        "siti.rahma@bintangtoedjoe.com",
			PasswordHash: defaultHash,
			Role:         domain.RoleSparePartStaff,
			IsActive:     true,
			LastLoginAt:  &last3,
			Scopes: []AuthScope{
				{ID: "sc-111", DivisionCode: domain.DivisionSparePart, DivisionName: "Spare Part", AreaCode: strPtr("SP-STORE"), AreaName: strPtr("Gudang Spare Part Engineering"), CanApprove: false, CanVerify: false, CanExport: true},
			},
		},
		{
			ID:           "11111111-1111-4111-8111-111111111199",
			EmployeeID:   "BT-MTC-099",
			Username:     "agus.nonaktif",
			FullName:     "Agus Nonaktif",
			Email:        "agus.nonaktif@bintangtoedjoe.com",
			PasswordHash: defaultHash,
			Role:         domain.RoleTechnician,
			IsActive:     false,
			Scopes:       []AuthScope{},
		},
	}

	for _, u := range seeds {
		r.users[u.ID] = u
	}

	// Seed initial login logs for /admin URS 1.1b viewer.
	r.loginLogs = append(r.loginLogs,
		LoginLogItem{
			ID:            "log-001",
			UserID:        strPtr("11111111-1111-4111-8111-111111111101"),
			UsernameInput: "gifari.it",
			FullName:      "Gifari Madia",
			Succeeded:     true,
			FailureReason: nil,
			IPAddress:     "192.168.10.15",
			UserAgent:     "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/131.0",
			OccurredAt:    last1.Format(time.RFC3339),
		},
		LoginLogItem{
			ID:            "log-002",
			UserID:        strPtr("11111111-1111-4111-8111-111111111102"),
			UsernameInput: "BT-MTC-002",
			FullName:      "Budi Santoso",
			Succeeded:     true,
			FailureReason: nil,
			IPAddress:     "192.168.10.28",
			UserAgent:     "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Edge/131.0",
			OccurredAt:    last2.Format(time.RFC3339),
		},
		LoginLogItem{
			ID:            "log-003",
			UserID:        strPtr("11111111-1111-4111-8111-111111111103"),
			UsernameInput: "andi.tek",
			FullName:      "Andi Pratama",
			Succeeded:     false,
			FailureReason: strPtr("INVALID_CREDENTIALS"),
			IPAddress:     "192.168.10.42",
			UserAgent:     "Mozilla/5.0 (Android 14; Mobile) Chrome/131.0",
			OccurredAt:    now.Add(-90 * time.Minute).Format(time.RFC3339),
		},
	)

	return r
}

func cloneUserRecord(u *userRecord) *userRecord {
	if u == nil {
		return nil
	}
	cp := *u
	if u.LockedUntil != nil {
		t := *u.LockedUntil
		cp.LockedUntil = &t
	}
	if u.LastLoginAt != nil {
		t := *u.LastLoginAt
		cp.LastLoginAt = &t
	}
	cp.Scopes = make([]AuthScope, len(u.Scopes))
	copy(cp.Scopes, u.Scopes)
	return &cp
}

func (r *memoryCoreRepo) FindUserByIdentifier(_ context.Context, identifier string) (*userRecord, error) {
	needle := strings.ToLower(strings.TrimSpace(identifier))
	if needle == "" {
		return nil, ErrUserNotFound
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, u := range r.users {
		if strings.ToLower(u.Username) == needle ||
			strings.ToLower(u.EmployeeID) == needle ||
			strings.ToLower(u.Email) == needle {
			return cloneUserRecord(u), nil
		}
	}
	return nil, ErrUserNotFound
}

func (r *memoryCoreRepo) FindUserByID(_ context.Context, id string) (*userRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	u, ok := r.users[strings.TrimSpace(id)]
	if !ok {
		return nil, ErrUserNotFound
	}
	return cloneUserRecord(u), nil
}

func (r *memoryCoreRepo) ListUsers(_ context.Context, filter userFilter) ([]AuthUser, error) {
	roleFilter := strings.ToUpper(strings.TrimSpace(filter.Role))
	divFilter := strings.ToUpper(strings.TrimSpace(filter.Division))
	searchFilter := strings.ToLower(strings.TrimSpace(filter.Search))

	r.mu.RLock()
	defer r.mu.RUnlock()

	list := make([]*userRecord, 0, len(r.users))
	for _, u := range r.users {
		list = append(list, u)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].EmployeeID < list[j].EmployeeID
	})

	out := make([]AuthUser, 0, len(list))
	for _, u := range list {
		if roleFilter != "" && strings.ToUpper(string(u.Role)) != roleFilter {
			continue
		}
		if divFilter != "" {
			hasDiv := false
			for _, sc := range u.Scopes {
				if strings.ToUpper(string(sc.DivisionCode)) == divFilter {
					hasDiv = true
					break
				}
			}
			if !hasDiv {
				continue
			}
		}
		if searchFilter != "" {
			haystack := strings.ToLower(strings.Join([]string{u.EmployeeID, u.Username, u.FullName, u.Email, string(u.Role)}, " "))
			if !strings.Contains(haystack, searchFilter) {
				continue
			}
		}
		out = append(out, u.toAuthUser())
	}
	return out, nil
}

func (r *memoryCoreRepo) RecordFailedAttempt(_ context.Context, userID string, maxAttempts int, lockoutDuration time.Duration, now time.Time) (int, *time.Time, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[userID]
	if !ok {
		return 0, nil, ErrUserNotFound
	}
	// If previous lockout already expired, reset attempt counter cleanly before incrementing.
	if u.LockedUntil != nil && !u.LockedUntil.After(now) {
		u.FailedLoginAttempts = 0
		u.LockedUntil = nil
	}
	u.FailedLoginAttempts++
	if u.FailedLoginAttempts >= maxAttempts {
		until := now.Add(lockoutDuration)
		u.LockedUntil = &until
		return u.FailedLoginAttempts, &until, nil
	}
	return u.FailedLoginAttempts, nil, nil
}

func (r *memoryCoreRepo) RecordLoginSuccess(_ context.Context, userID string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[userID]
	if !ok {
		return ErrUserNotFound
	}
	u.FailedLoginAttempts = 0
	u.LockedUntil = nil
	t := now.In(wibLocation())
	u.LastLoginAt = &t
	return nil
}

func (r *memoryCoreRepo) ReplaceUserScopes(_ context.Context, userID string, inputs []ScopeInput) ([]AuthScope, []AuthScope, error) {
	normalized, err := normalizeScopeInputs(inputs)
	if err != nil {
		return nil, nil, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[userID]
	if !ok {
		return nil, nil, ErrUserNotFound
	}

	before := make([]AuthScope, len(u.Scopes))
	copy(before, u.Scopes)

	after := make([]AuthScope, 0, len(normalized))
	for _, sc := range normalized {
		r.nextScopeID++
		divName, _ := divisionNameByCode(sc.DivisionCode)
		areaCode := strings.ToUpper(strings.TrimSpace(sc.AreaCode))
		after = append(after, AuthScope{
			ID:           fmt.Sprintf("sc-%d", r.nextScopeID),
			DivisionCode: sc.DivisionCode,
			DivisionName: divName,
			AreaCode:     strPtr(areaCode),
			AreaName:     areaNameByCode(areaCode),
			CanApprove:   sc.CanApprove,
			CanVerify:    sc.CanVerify,
			CanExport:    sc.CanExport,
		})
	}
	u.Scopes = after

	afterCopy := make([]AuthScope, len(after))
	copy(afterCopy, after)
	return before, afterCopy, nil
}

func (r *memoryCoreRepo) InsertLoginLog(_ context.Context, userID *string, usernameInput string, succeeded bool, failureReason, ipAddress, userAgent string, occurredAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextLogID++
	fullName := ""
	if userID != nil {
		if u, ok := r.users[*userID]; ok {
			fullName = u.FullName
		}
	}
	r.loginLogs = append(r.loginLogs, LoginLogItem{
		ID:            fmt.Sprintf("log-%d", r.nextLogID),
		UserID:        userID,
		UsernameInput: truncateString(usernameInput, 80),
		FullName:      fullName,
		Succeeded:     succeeded,
		FailureReason: strPtr(failureReason),
		IPAddress:     ipAddress,
		UserAgent:     userAgent,
		OccurredAt:    occurredAt.In(wibLocation()).Format(time.RFC3339),
	})
	return nil
}

func (r *memoryCoreRepo) ListLoginLogs(_ context.Context, filter loginLogFilter) ([]LoginLogItem, int, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	search := strings.ToLower(strings.TrimSpace(filter.Search))

	r.mu.RLock()
	defer r.mu.RUnlock()

	matched := make([]LoginLogItem, 0, len(r.loginLogs))
	for i := len(r.loginLogs) - 1; i >= 0; i-- {
		it := r.loginLogs[i]
		if filter.Succeeded != nil && it.Succeeded != *filter.Succeeded {
			continue
		}
		if search != "" {
			reason := ""
			if it.FailureReason != nil {
				reason = *it.FailureReason
			}
			haystack := strings.ToLower(strings.Join([]string{it.UsernameInput, it.FullName, reason, it.IPAddress}, " "))
			if !strings.Contains(haystack, search) {
				continue
			}
		}
		matched = append(matched, it)
	}
	total := len(matched)
	if len(matched) > limit {
		matched = matched[:limit]
	}
	return matched, total, nil
}

// ============================================================================
// PostgreSQL Repository (Live DB mode when store != nil && store.DB != nil)
// ============================================================================

type postgresCoreRepo struct {
	db *sql.DB
}

func (r *postgresCoreRepo) FindUserByIdentifier(ctx context.Context, identifier string) (*userRecord, error) {
	needle := strings.TrimSpace(identifier)
	if needle == "" {
		return nil, ErrUserNotFound
	}
	row := r.db.QueryRowContext(ctx, `
		SELECT id::text, employee_id, username, full_name, email, password_hash,
		       role, is_active, failed_login_attempts, locked_until, last_login_at
		FROM users
		WHERE LOWER(username) = LOWER($1)
		   OR LOWER(employee_id) = LOWER($1)
		   OR LOWER(email) = LOWER($1)
		LIMIT 1
	`, needle)
	u, err := scanUserRow(row)
	if err != nil {
		return nil, err
	}
	scopes, err := r.loadUserScopes(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	u.Scopes = scopes
	return u, nil
}

func (r *postgresCoreRepo) FindUserByID(ctx context.Context, id string) (*userRecord, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id::text, employee_id, username, full_name, email, password_hash,
		       role, is_active, failed_login_attempts, locked_until, last_login_at
		FROM users
		WHERE id::text = $1
		LIMIT 1
	`, strings.TrimSpace(id))
	u, err := scanUserRow(row)
	if err != nil {
		return nil, err
	}
	scopes, err := r.loadUserScopes(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	u.Scopes = scopes
	return u, nil
}

func scanUserRow(row *sql.Row) (*userRecord, error) {
	var (
		u           userRecord
		roleStr     string
		lockedUntil sql.NullTime
		lastLogin   sql.NullTime
	)
	if err := row.Scan(
		&u.ID, &u.EmployeeID, &u.Username, &u.FullName, &u.Email, &u.PasswordHash,
		&roleStr, &u.IsActive, &u.FailedLoginAttempts, &lockedUntil, &lastLogin,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	u.Role = domain.Role(roleStr)
	if lockedUntil.Valid {
		t := lockedUntil.Time
		u.LockedUntil = &t
	}
	if lastLogin.Valid {
		t := lastLogin.Time
		u.LastLoginAt = &t
	}
	return &u, nil
}

func (r *postgresCoreRepo) loadUserScopes(ctx context.Context, userID string) ([]AuthScope, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT us.id::text, d.code, d.name, pa.code, pa.name,
		       us.can_approve, us.can_verify, us.can_export
		FROM user_scopes us
		JOIN divisions d ON d.id = us.division_id
		LEFT JOIN plants_areas pa ON pa.id = us.area_id
		WHERE us.user_id = $1::uuid
		ORDER BY d.code ASC, COALESCE(pa.code, '') ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	scopes := make([]AuthScope, 0)
	for rows.Next() {
		var (
			sc       AuthScope
			divCode  string
			areaCode sql.NullString
			areaName sql.NullString
		)
		if err := rows.Scan(&sc.ID, &divCode, &sc.DivisionName, &areaCode, &areaName, &sc.CanApprove, &sc.CanVerify, &sc.CanExport); err != nil {
			return nil, err
		}
		sc.DivisionCode = domain.DivisionCode(divCode)
		if areaCode.Valid {
			v := areaCode.String
			sc.AreaCode = &v
		}
		if areaName.Valid {
			v := areaName.String
			sc.AreaName = &v
		}
		scopes = append(scopes, sc)
	}
	return scopes, rows.Err()
}

func (r *postgresCoreRepo) ListUsers(ctx context.Context, filter userFilter) ([]AuthUser, error) {
	var conds []string
	var args []any
	idx := 1

	if v := strings.ToUpper(strings.TrimSpace(filter.Role)); v != "" {
		conds = append(conds, fmt.Sprintf("u.role = $%d", idx))
		args = append(args, v)
		idx++
	}
	if v := strings.ToUpper(strings.TrimSpace(filter.Division)); v != "" {
		conds = append(conds, fmt.Sprintf("EXISTS (SELECT 1 FROM user_scopes us JOIN divisions d ON d.id = us.division_id WHERE us.user_id = u.id AND d.code = $%d)", idx))
		args = append(args, v)
		idx++
	}
	if v := strings.TrimSpace(filter.Search); v != "" {
		pattern := "%" + v + "%"
		conds = append(conds, fmt.Sprintf("(u.employee_id ILIKE $%d OR u.username ILIKE $%d OR u.full_name ILIKE $%d OR u.email ILIKE $%d)", idx, idx, idx, idx))
		args = append(args, pattern)
		idx++
	}
	whereClause := ""
	if len(conds) > 0 {
		whereClause = "WHERE " + strings.Join(conds, " AND ")
	}

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT u.id::text, u.employee_id, u.username, u.full_name, u.email,
		       u.role, u.is_active, u.last_login_at
		FROM users u
		%s
		ORDER BY u.employee_id ASC
	`, whereClause), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := make([]AuthUser, 0)
	for rows.Next() {
		var (
			u         AuthUser
			roleStr   string
			lastLogin sql.NullTime
		)
		if err := rows.Scan(&u.ID, &u.EmployeeID, &u.Username, &u.FullName, &u.Email, &roleStr, &u.IsActive, &lastLogin); err != nil {
			return nil, err
		}
		u.Role = domain.Role(roleStr)
		if lastLogin.Valid {
			t := lastLogin.Time
			u.LastLoginAt = formatWIBPtr(&t)
		}
		scopes, err := r.loadUserScopes(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		u.Scopes = scopes
		users = append(users, u)
	}
	return users, rows.Err()
}

func (r *postgresCoreRepo) RecordFailedAttempt(ctx context.Context, userID string, maxAttempts int, lockoutDuration time.Duration, now time.Time) (int, *time.Time, error) {
	var attempts int
	var lockedUntil sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		UPDATE users
		SET failed_login_attempts = CASE
				WHEN locked_until IS NOT NULL AND locked_until <= $2 THEN 1
				ELSE failed_login_attempts + 1
			END,
			locked_until = CASE
				WHEN (CASE WHEN locked_until IS NOT NULL AND locked_until <= $2 THEN 1 ELSE failed_login_attempts + 1 END) >= $3
					THEN $4
				ELSE NULL
			END,
			updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING failed_login_attempts, locked_until
	`, userID, now, maxAttempts, now.Add(lockoutDuration)).Scan(&attempts, &lockedUntil)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil, ErrUserNotFound
		}
		return 0, nil, err
	}
	if lockedUntil.Valid {
		t := lockedUntil.Time
		return attempts, &t, nil
	}
	return attempts, nil, nil
}

func (r *postgresCoreRepo) RecordLoginSuccess(ctx context.Context, userID string, now time.Time) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE users
		SET failed_login_attempts = 0,
		    locked_until = NULL,
		    last_login_at = $2,
		    updated_at = NOW()
		WHERE id = $1::uuid
	`, userID, now)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r *postgresCoreRepo) ReplaceUserScopes(ctx context.Context, userID string, inputs []ScopeInput) ([]AuthScope, []AuthScope, error) {
	normalized, err := normalizeScopeInputs(inputs)
	if err != nil {
		return nil, nil, err
	}
	if _, err := r.FindUserByID(ctx, userID); err != nil {
		return nil, nil, err
	}
	before, err := r.loadUserScopes(ctx, userID)
	if err != nil {
		return nil, nil, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if _, err := tx.ExecContext(ctx, `DELETE FROM user_scopes WHERE user_id = $1::uuid`, userID); err != nil {
		return nil, nil, err
	}

	for _, sc := range normalized {
		var divID string
		if err := tx.QueryRowContext(ctx, `SELECT id::text FROM divisions WHERE code = $1`, string(sc.DivisionCode)).Scan(&divID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, nil, ErrInvalidDivision
			}
			return nil, nil, err
		}

		var areaID any
		if code := strings.ToUpper(strings.TrimSpace(sc.AreaCode)); code != "" {
			var foundAreaID string
			err := tx.QueryRowContext(ctx, `SELECT id::text FROM plants_areas WHERE code = $1`, code).Scan(&foundAreaID)
			if err == nil {
				areaID = foundAreaID
			}
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO user_scopes (user_id, division_id, area_id, can_approve, can_verify, can_export)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6)
		`, userID, divID, areaID, sc.CanApprove, sc.CanVerify, sc.CanExport); err != nil {
			return nil, nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}

	after, err := r.loadUserScopes(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	return before, after, nil
}

func (r *postgresCoreRepo) InsertLoginLog(ctx context.Context, userID *string, usernameInput string, succeeded bool, failureReason, ipAddress, userAgent string, occurredAt time.Time) error {
	var uid any
	if userID != nil && strings.TrimSpace(*userID) != "" {
		uid = strings.TrimSpace(*userID)
	}
	var ip any
	if parsed := net.ParseIP(strings.TrimSpace(ipAddress)); parsed != nil {
		ip = parsed.String()
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO auth_login_logs (user_id, username_input, succeeded, failure_reason, ip_address, user_agent, occurred_at)
		VALUES ($1::uuid, $2, $3, NULLIF($4, ''), $5::inet, NULLIF($6, ''), $7)
	`, uid, truncateString(usernameInput, 80), succeeded, truncateString(failureReason, 120), ip, userAgent, occurredAt)
	return err
}

func (r *postgresCoreRepo) ListLoginLogs(ctx context.Context, filter loginLogFilter) ([]LoginLogItem, int, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	var conds []string
	var args []any
	idx := 1
	if filter.Succeeded != nil {
		conds = append(conds, fmt.Sprintf("l.succeeded = $%d", idx))
		args = append(args, *filter.Succeeded)
		idx++
	}
	if v := strings.TrimSpace(filter.Search); v != "" {
		pattern := "%" + v + "%"
		conds = append(conds, fmt.Sprintf("(l.username_input ILIKE $%d OR COALESCE(u.full_name, '') ILIKE $%d OR COALESCE(l.failure_reason, '') ILIKE $%d)", idx, idx, idx))
		args = append(args, pattern)
		idx++
	}
	whereClause := ""
	if len(conds) > 0 {
		whereClause = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM auth_login_logs l
		LEFT JOIN users u ON u.id = l.user_id
	`+" "+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT l.id::text, l.user_id::text, l.username_input, COALESCE(u.full_name, ''),
		       l.succeeded, l.failure_reason, COALESCE(host(l.ip_address), ''),
		       COALESCE(l.user_agent, ''), l.occurred_at
		FROM auth_login_logs l
		LEFT JOIN users u ON u.id = l.user_id
		%s
		ORDER BY l.occurred_at DESC
		LIMIT $%d
	`, whereClause, idx), append(args, limit)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]LoginLogItem, 0, limit)
	for rows.Next() {
		var (
			it            LoginLogItem
			uid           sql.NullString
			failureReason sql.NullString
			occurredAt    time.Time
		)
		if err := rows.Scan(&it.ID, &uid, &it.UsernameInput, &it.FullName, &it.Succeeded, &failureReason, &it.IPAddress, &it.UserAgent, &occurredAt); err != nil {
			return nil, 0, err
		}
		if uid.Valid {
			v := uid.String
			it.UserID = &v
		}
		if failureReason.Valid {
			v := failureReason.String
			it.FailureReason = &v
		}
		it.OccurredAt = occurredAt.In(wibLocation()).Format(time.RFC3339)
		items = append(items, it)
	}
	return items, total, rows.Err()
}

func normalizeScopeInputs(inputs []ScopeInput) ([]ScopeInput, error) {
	seen := make(map[string]struct{}, len(inputs))
	out := make([]ScopeInput, 0, len(inputs))
	for _, sc := range inputs {
		code := domain.DivisionCode(strings.ToUpper(strings.TrimSpace(string(sc.DivisionCode))))
		if _, ok := divisionNameByCode(code); !ok {
			return nil, ErrInvalidDivision
		}
		area := strings.ToUpper(strings.TrimSpace(sc.AreaCode))
		key := string(code) + "|" + area
		if _, dup := seen[key]; dup {
			return nil, ErrDuplicateScope
		}
		seen[key] = struct{}{}
		out = append(out, ScopeInput{
			DivisionCode: code,
			AreaCode:     area,
			CanApprove:   sc.CanApprove,
			CanVerify:    sc.CanVerify,
			CanExport:    sc.CanExport,
		})
	}
	return out, nil
}

func truncateString(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
