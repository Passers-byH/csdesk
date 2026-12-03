package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrLeadNotFound      = errors.New("lead not found")
	ErrLeadConfirmRequired = errors.New("修改转化结果需要二次确认")
	ErrLeadBadConvert      = errors.New("无效的转化结果")
)

// Lead conversion result codes (manual CRM states).
const (
	LeadConvertPending   = "pending"   // 未转化
	LeadConvertFollowing = "following" // 跟进中
	LeadConvertSigned    = "signed"    // 已签约
	LeadConvertLost      = "lost"      // 未成交
	LeadConvertEnded     = "ended"     // 已结束
)

// NormalizeLeadConvert returns a valid convert_result code.
func NormalizeLeadConvert(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case LeadConvertFollowing, "follow", "跟进中":
		return LeadConvertFollowing
	case LeadConvertSigned, "签约", "已签约":
		return LeadConvertSigned
	case LeadConvertLost, "未成交", "流失":
		return LeadConvertLost
	case LeadConvertEnded, "结束", "已结束", "解约":
		return LeadConvertEnded
	case LeadConvertPending, "", "未转化":
		return LeadConvertPending
	default:
		return ""
	}
}

// Lead source codes.
const (
	LeadSourceChat  = "chat"  // 聊天过程留资 / 消息自动识别
	LeadSourceAds   = "ads"   // 广告页留资
	LeadSourceStaff = "staff" // 坐席手工录入
)

// NormalizeLeadSource maps free-form source labels to a stable code.
func NormalizeLeadSource(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case LeadSourceAds, "ad", "landing", "广告", "广告页":
		return LeadSourceAds
	case LeadSourceStaff, "desk", "坐席", "人工录入":
		return LeadSourceStaff
	case LeadSourceChat, "聊天", "会话", "auto", "":
		return LeadSourceChat
	default:
		return LeadSourceChat
	}
}

// LeadUser is a durable CRM lead (留资用户), isolated by CS group.
type LeadUser struct {
	ID            string  `json:"id"`
	SessionID     string  `json:"sessionId,omitempty"`
	UserID        string  `json:"userId,omitempty"`
	GroupID       string  `json:"groupId"`
	Name          string  `json:"name"`
	Phone         string  `json:"phone"`
	Address       string  `json:"address"`
	ClientIP      string  `json:"clientIp,omitempty"`
	UserLat       float64 `json:"userLat,omitempty"`
	UserLng       float64 `json:"userLng,omitempty"`
	Source        string  `json:"source"` // chat | ads | staff
	Stage         string  `json:"stage,omitempty"`
	CSID          string  `json:"csId,omitempty"`
	CSName        string  `json:"csName,omitempty"`
	ConvertResult string  `json:"convertResult"`
	ConvertNote   string  `json:"convertNote,omitempty"`
	SignedAt      int64   `json:"signedAt,omitempty"`
	EndedAt       int64   `json:"endedAt,omitempty"`
	PeriodAmount  float64 `json:"periodAmount,omitempty"`
	Deposit       float64 `json:"deposit,omitempty"`
	ConvertBy     string  `json:"convertBy,omitempty"`
	ConvertAt     int64   `json:"convertAt,omitempty"`
	CreatedAt     int64   `json:"createdAt"`
	UpdatedAt     int64   `json:"updatedAt"`
}

func (l LeadUser) Complete() bool {
	return strings.TrimSpace(l.Phone) != "" &&
		strings.TrimSpace(l.Name) != "" &&
		strings.TrimSpace(l.Address) != ""
}

// LeadVisibleToGroup is true when a CS in groupID may view the lead.
func LeadVisibleToGroup(lead LeadUser, groupID string) bool {
	return SameGroup(lead.GroupID, groupID)
}

type LeadStore struct {
	pool *pgxpool.Pool
}

func NewLeadStore(pool *pgxpool.Pool) *LeadStore {
	return &LeadStore{pool: pool}
}

func (l *LeadStore) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

const leadSelectCols = `
	id, session_id, user_id, group_id, name, phone, address, client_ip,
	user_lat, user_lng, COALESCE(source, 'chat'), stage, cs_id, cs_name,
	COALESCE(convert_result, 'pending'), COALESCE(convert_note, ''),
	COALESCE(signed_at, 0), COALESCE(ended_at, 0),
	COALESCE(period_amount, 0), COALESCE(deposit, 0),
	COALESCE(convert_by, ''), COALESCE(convert_at, 0),
	created_at, updated_at`

func scanLead(row interface{ Scan(dest ...any) error }) (*LeadUser, error) {
	var lead LeadUser
	err := row.Scan(
		&lead.ID, &lead.SessionID, &lead.UserID, &lead.GroupID,
		&lead.Name, &lead.Phone, &lead.Address, &lead.ClientIP,
		&lead.UserLat, &lead.UserLng, &lead.Source, &lead.Stage, &lead.CSID, &lead.CSName,
		&lead.ConvertResult, &lead.ConvertNote,
		&lead.SignedAt, &lead.EndedAt, &lead.PeriodAmount, &lead.Deposit,
		&lead.ConvertBy, &lead.ConvertAt,
		&lead.CreatedAt, &lead.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	lead.Source = NormalizeLeadSource(lead.Source)
	lead.GroupID = NormalizeGroupID(lead.GroupID)
	if lead.ConvertResult = NormalizeLeadConvert(lead.ConvertResult); lead.ConvertResult == "" {
		lead.ConvertResult = LeadConvertPending
	}
	return &lead, nil
}

// ResolveLeadGroup picks the owning CS group for a lead from session + geo.
func ResolveLeadGroup(sess Session, groups []CSGroup) string {
	if g := strings.TrimSpace(sess.GroupID); g != "" && g != "general" {
		return NormalizeGroupID(g)
	}
	if sess.UserLat != 0 || sess.UserLng != 0 {
		ids := RankedGroupIDs(groups, sess.UserLat, sess.UserLng)
		if len(ids) > 0 {
			return NormalizeGroupID(ids[0])
		}
	}
	if g := strings.TrimSpace(sess.Skill); g != "" {
		return NormalizeGroupID(g)
	}
	return NormalizeGroupID(sess.GroupID)
}

// mergeLeadSource keeps ads as the first-touch source; staff only fills empty.
func mergeLeadSource(existing, incoming string) string {
	cur := NormalizeLeadSource(existing)
	next := NormalizeLeadSource(incoming)
	if cur == LeadSourceAds {
		return LeadSourceAds
	}
	if next == LeadSourceAds {
		return LeadSourceAds
	}
	if cur == "" || cur == LeadSourceChat {
		return next
	}
	if next == LeadSourceStaff && cur == LeadSourceChat {
		return LeadSourceStaff
	}
	return cur
}

// UpsertFromSession writes/merges lead fields into lead_users, bound to a CS group.
func (l *LeadStore) UpsertFromSession(sess Session, groups []CSGroup, source string) (*LeadUser, error) {
	if strings.TrimSpace(sess.Phone) == "" &&
		strings.TrimSpace(sess.LeadName) == "" &&
		strings.TrimSpace(sess.Address) == "" &&
		strings.TrimSpace(sess.ClientIP) == "" {
		return nil, nil
	}

	ctx, cancel := l.ctx()
	defer cancel()

	existing, err := l.GetBySessionID(sess.ID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	groupID := ResolveLeadGroup(sess, groups)
	src := NormalizeLeadSource(source)

	name := strings.TrimSpace(sess.LeadName)
	if name == "" {
		name = strings.TrimSpace(sess.UserName)
	}

	if existing != nil {
		// Keep ownership group unless it was unset/general and we can resolve better.
		if existing.GroupID != "" && existing.GroupID != "general" {
			groupID = existing.GroupID
		}
		if v := strings.TrimSpace(sess.LeadName); v != "" {
			existing.Name = v
		} else if existing.Name == "" && name != "" {
			existing.Name = name
		}
		if v := strings.TrimSpace(sess.Phone); v != "" {
			existing.Phone = v
		}
		if v := strings.TrimSpace(sess.Address); v != "" {
			existing.Address = v
		}
		if v := strings.TrimSpace(sess.ClientIP); v != "" {
			existing.ClientIP = v
		}
		if sess.UserLat != 0 || sess.UserLng != 0 {
			existing.UserLat = sess.UserLat
			existing.UserLng = sess.UserLng
		}
		existing.UserID = sess.UserID
		existing.Stage = sess.Stage
		existing.CSID = sess.CSID
		existing.CSName = sess.CSName
		existing.GroupID = NormalizeGroupID(groupID)
		existing.Source = mergeLeadSource(existing.Source, src)
		existing.UpdatedAt = now
		_, err = l.pool.Exec(ctx, `
			UPDATE lead_users SET
				user_id=$2, group_id=$3, name=$4, phone=$5, address=$6, client_ip=$7,
				user_lat=$8, user_lng=$9, source=$10, stage=$11, cs_id=$12, cs_name=$13, updated_at=$14
			WHERE id=$1`,
			existing.ID, existing.UserID, existing.GroupID, existing.Name, existing.Phone,
			existing.Address, existing.ClientIP, existing.UserLat, existing.UserLng, existing.Source,
			existing.Stage, existing.CSID, existing.CSName, existing.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		return existing, nil
	}

	lead := &LeadUser{
		ID:        uuid.NewString(),
		SessionID: sess.ID,
		UserID:    sess.UserID,
		GroupID:   NormalizeGroupID(groupID),
		Name:      name,
		Phone:     strings.TrimSpace(sess.Phone),
		Address:   strings.TrimSpace(sess.Address),
		ClientIP:  strings.TrimSpace(sess.ClientIP),
		UserLat:   sess.UserLat,
		UserLng:   sess.UserLng,
		Source:    src,
		Stage:     sess.Stage,
		CSID:      sess.CSID,
		CSName:    sess.CSName,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if lead.CreatedAt == 0 && sess.CreatedAt > 0 {
		lead.CreatedAt = sess.CreatedAt
	}
	_, err = l.pool.Exec(ctx, `
		INSERT INTO lead_users (
			id, session_id, user_id, group_id, name, phone, address, client_ip,
			user_lat, user_lng, source, stage, cs_id, cs_name, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		ON CONFLICT (session_id) WHERE session_id <> '' DO UPDATE SET
			user_id=EXCLUDED.user_id,
			group_id=CASE
				WHEN lead_users.group_id <> '' AND lead_users.group_id <> 'general'
				THEN lead_users.group_id ELSE EXCLUDED.group_id END,
			name=CASE WHEN EXCLUDED.name <> '' THEN EXCLUDED.name ELSE lead_users.name END,
			phone=CASE WHEN EXCLUDED.phone <> '' THEN EXCLUDED.phone ELSE lead_users.phone END,
			address=CASE WHEN EXCLUDED.address <> '' THEN EXCLUDED.address ELSE lead_users.address END,
			client_ip=CASE WHEN EXCLUDED.client_ip <> '' THEN EXCLUDED.client_ip ELSE lead_users.client_ip END,
			user_lat=CASE WHEN EXCLUDED.user_lat <> 0 OR EXCLUDED.user_lng <> 0 THEN EXCLUDED.user_lat ELSE lead_users.user_lat END,
			user_lng=CASE WHEN EXCLUDED.user_lat <> 0 OR EXCLUDED.user_lng <> 0 THEN EXCLUDED.user_lng ELSE lead_users.user_lng END,
			source=CASE
				WHEN lead_users.source = 'ads' THEN lead_users.source
				WHEN EXCLUDED.source = 'ads' THEN EXCLUDED.source
				WHEN lead_users.source = '' OR lead_users.source = 'chat' THEN EXCLUDED.source
				ELSE lead_users.source END,
			stage=EXCLUDED.stage,
			cs_id=EXCLUDED.cs_id,
			cs_name=EXCLUDED.cs_name,
			updated_at=EXCLUDED.updated_at
		`,
		lead.ID, lead.SessionID, lead.UserID, lead.GroupID, lead.Name, lead.Phone, lead.Address,
		lead.ClientIP, lead.UserLat, lead.UserLng, lead.Source, lead.Stage, lead.CSID, lead.CSName,
		lead.CreatedAt, lead.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	// Re-read in case ON CONFLICT updated an existing row with different id.
	if out, e := l.GetBySessionID(sess.ID); e == nil && out != nil {
		return out, nil
	}
	return lead, nil
}

// SyncSessionMeta refreshes stage/CS/group on the lead linked to a session.
func (l *LeadStore) SyncSessionMeta(sess Session, forceGroup bool) error {
	ctx, cancel := l.ctx()
	defer cancel()
	now := time.Now().UnixMilli()
	groupID := NormalizeGroupID(sess.GroupID)
	if groupID == "general" {
		groupID = NormalizeGroupID(sess.Skill)
	}
	if forceGroup {
		_, err := l.pool.Exec(ctx, `
			UPDATE lead_users SET
				group_id=$2, stage=$3, cs_id=$4, cs_name=$5, user_id=$6, updated_at=$7
			WHERE session_id=$1`,
			sess.ID, groupID, sess.Stage, sess.CSID, sess.CSName, sess.UserID, now,
		)
		return err
	}
	_, err := l.pool.Exec(ctx, `
		UPDATE lead_users SET
			group_id=CASE
				WHEN group_id <> '' AND group_id <> 'general' THEN group_id
				ELSE $2 END,
			stage=$3, cs_id=$4, cs_name=$5, user_id=$6, updated_at=$7
		WHERE session_id=$1`,
		sess.ID, groupID, sess.Stage, sess.CSID, sess.CSName, sess.UserID, now,
	)
	return err
}

func (l *LeadStore) Get(id string) (*LeadUser, error) {
	ctx, cancel := l.ctx()
	defer cancel()
	row := l.pool.QueryRow(ctx, `SELECT `+leadSelectCols+` FROM lead_users WHERE id=$1`, id)
	lead, err := scanLead(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrLeadNotFound
	}
	return lead, err
}

func (l *LeadStore) GetBySessionID(sessionID string) (*LeadUser, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, nil
	}
	ctx, cancel := l.ctx()
	defer cancel()
	row := l.pool.QueryRow(ctx, `SELECT `+leadSelectCols+` FROM lead_users WHERE session_id=$1`, sessionID)
	lead, err := scanLead(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return lead, err
}

// AllowedLeadPageSizes are the only valid pageSize values for lead list queries.
var AllowedLeadPageSizes = []int{10, 20, 50}

// NormalizeLeadPageSize clamps pageSize to 10, 20, or 50 (default 10).
func NormalizeLeadPageSize(n int) int {
	switch n {
	case 20, 50:
		return n
	default:
		return 10
	}
}

// LeadListQuery is the filter + pagination input for listing 留资用户.
type LeadListQuery struct {
	GroupID       string // enforce viewer group (non-admin); empty = all
	FilterGroup   string // optional admin filter
	Stage         string
	ConvertResult string
	Source        string // chat | ads | staff | all/empty
	Q             string
	OnlyComplete  bool
	// Date filters as yyyy-MM-dd (inclusive day range). Zero/empty = no bound.
	CreatedFrom string
	CreatedTo   string
	SignedFrom  string
	SignedTo    string
	EndedFrom   string
	EndedTo     string
	Page        int
	PageSize    int
}

// ParseLeadDayStart returns local-midnight ms for yyyy-MM-dd, or 0 if invalid.
func ParseLeadDayStart(ymd string) int64 {
	ymd = strings.TrimSpace(ymd)
	if ymd == "" {
		return 0
	}
	t, err := time.ParseInLocation("2006-01-02", ymd, time.Local)
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}

// ParseLeadDayEndExclusive returns next-day midnight ms (exclusive end), or 0.
func ParseLeadDayEndExclusive(ymd string) int64 {
	start := ParseLeadDayStart(ymd)
	if start == 0 {
		return 0
	}
	return start + 24*60*60*1000
}

// LeadPage is a paginated lead list result.
type LeadPage struct {
	Items      []LeadUser `json:"items"`
	Total      int        `json:"total"`
	Page       int        `json:"page"`
	PageSize   int        `json:"pageSize"`
	WithPhone  int        `json:"withPhone"`
	Complete   int        `json:"complete"`
}

func (l *LeadStore) List() ([]LeadUser, error) {
	page, err := l.ListPage(LeadListQuery{Page: 1, PageSize: 50})
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

func (l *LeadStore) ListByGroup(groupID string) ([]LeadUser, error) {
	page, err := l.ListPage(LeadListQuery{GroupID: groupID, Page: 1, PageSize: 50})
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

func (l *LeadStore) ListPage(q LeadListQuery) (*LeadPage, error) {
	pageSize := NormalizeLeadPageSize(q.PageSize)
	page := q.Page
	if page < 1 {
		page = 1
	}

	where := make([]string, 0, 6)
	args := make([]any, 0, 8)
	argN := 1

	if g := strings.TrimSpace(q.GroupID); g != "" {
		where = append(where, fmt.Sprintf("group_id=$%d", argN))
		args = append(args, NormalizeGroupID(g))
		argN++
	} else if g := strings.TrimSpace(q.FilterGroup); g != "" && g != "all" {
		where = append(where, fmt.Sprintf("group_id=$%d", argN))
		args = append(args, NormalizeGroupID(g))
		argN++
	}
	if st := strings.TrimSpace(q.Stage); st != "" && st != "all" {
		where = append(where, fmt.Sprintf("stage=$%d", argN))
		args = append(args, st)
		argN++
	}
	if cr := NormalizeLeadConvert(q.ConvertResult); cr != "" && strings.TrimSpace(q.ConvertResult) != "" && strings.TrimSpace(q.ConvertResult) != "all" {
		where = append(where, fmt.Sprintf("convert_result=$%d", argN))
		args = append(args, cr)
		argN++
	}
	if src := strings.TrimSpace(q.Source); src != "" && src != "all" {
		where = append(where, fmt.Sprintf("source=$%d", argN))
		args = append(args, NormalizeLeadSource(src))
		argN++
	}
	if q.OnlyComplete {
		where = append(where, "phone <> '' AND name <> '' AND address <> ''")
	}
	if raw := strings.TrimSpace(q.Q); raw != "" {
		like := "%" + strings.ToLower(raw) + "%"
		where = append(where, fmt.Sprintf(
			`(lower(name) LIKE $%d OR lower(phone) LIKE $%d OR lower(address) LIKE $%d OR lower(client_ip) LIKE $%d OR lower(group_id) LIKE $%d OR lower(cs_name) LIKE $%d)`,
			argN, argN, argN, argN, argN, argN,
		))
		args = append(args, like)
		argN++
	}
	addDayRange := func(col string, fromYMD, toYMD string) {
		if from := ParseLeadDayStart(fromYMD); from > 0 {
			where = append(where, fmt.Sprintf("%s >= $%d", col, argN))
			args = append(args, from)
			argN++
		}
		if toEx := ParseLeadDayEndExclusive(toYMD); toEx > 0 {
			where = append(where, fmt.Sprintf("%s > 0 AND %s < $%d", col, col, argN))
			args = append(args, toEx)
			argN++
		}
	}
	addDayRange("created_at", q.CreatedFrom, q.CreatedTo)
	addDayRange("signed_at", q.SignedFrom, q.SignedTo)
	addDayRange("ended_at", q.EndedFrom, q.EndedTo)

	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	ctx, cancel := l.ctx()
	defer cancel()

	var total, withPhone, complete int
	countSQL := `SELECT COUNT(*),
		COUNT(*) FILTER (WHERE phone <> ''),
		COUNT(*) FILTER (WHERE phone <> '' AND name <> '' AND address <> '')
		FROM lead_users` + clause
	if err := l.pool.QueryRow(ctx, countSQL, args...).Scan(&total, &withPhone, &complete); err != nil {
		return nil, err
	}

	pages := total / pageSize
	if total%pageSize != 0 {
		pages++
	}
	if pages == 0 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	offset := (page - 1) * pageSize

	listArgs := append(append([]any{}, args...), pageSize, offset)
	listSQL := `SELECT ` + leadSelectCols + ` FROM lead_users` + clause +
		fmt.Sprintf(` ORDER BY updated_at DESC LIMIT $%d OFFSET $%d`, argN, argN+1)

	rows, err := l.pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]LeadUser, 0, pageSize)
	for rows.Next() {
		lead, err := scanLead(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *lead)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &LeadPage{
		Items:     items,
		Total:     total,
		Page:      page,
		PageSize:  pageSize,
		WithPhone: withPhone,
		Complete:  complete,
	}, nil
}

// LeadStaffPatch is the staff update payload for contact + conversion fields.
type LeadStaffPatch struct {
	Name          string
	Phone         string
	Address       string
	GroupID       string
	ConvertResult string
	ConvertNote   string
	SignedAt      int64
	EndedAt       int64
	PeriodAmount  float64
	Deposit       float64
	Confirm       bool   // required when convert_result changes
	OperatorID    string // staff user id for audit
	OperatorName  string
}

// UpdateStaff merges staff edits; changing convert_result requires Confirm=true.
func (l *LeadStore) UpdateStaff(id string, patch LeadStaffPatch, allowGroupChange bool) (*LeadUser, error) {
	existing, err := l.Get(id)
	if err != nil {
		return nil, err
	}
	// 用户留资（姓名/手机/地址/分组）不可由后台修改，仅可更新转化相关字段。
	_ = patch.Name
	_ = patch.Phone
	_ = patch.Address
	_ = allowGroupChange
	_ = patch.GroupID

	nextConvert := existing.ConvertResult
	if strings.TrimSpace(patch.ConvertResult) != "" {
		nextConvert = NormalizeLeadConvert(patch.ConvertResult)
		if nextConvert == "" {
			return nil, ErrLeadBadConvert
		}
	}
	convertChanged := nextConvert != existing.ConvertResult
	if convertChanged && !patch.Confirm {
		return nil, ErrLeadConfirmRequired
	}

	existing.ConvertNote = strings.TrimSpace(patch.ConvertNote)
	existing.SignedAt = patch.SignedAt
	existing.EndedAt = patch.EndedAt
	if existing.EndedAt > 0 && existing.SignedAt > 0 && existing.EndedAt < existing.SignedAt {
		return nil, fmt.Errorf("结束时间不能早于签约时间")
	}
	if patch.PeriodAmount < 0 || patch.Deposit < 0 {
		return nil, fmt.Errorf("金额不能为负数")
	}
	existing.PeriodAmount = patch.PeriodAmount
	existing.Deposit = patch.Deposit
	now := time.Now().UnixMilli()
	if convertChanged {
		existing.ConvertResult = nextConvert
		existing.ConvertAt = now
		if patch.OperatorName != "" {
			existing.ConvertBy = patch.OperatorName
		} else {
			existing.ConvertBy = patch.OperatorID
		}
		if existing.ConvertResult == LeadConvertSigned && existing.SignedAt == 0 {
			existing.SignedAt = now
		}
		if existing.ConvertResult == LeadConvertEnded && existing.EndedAt == 0 {
			existing.EndedAt = now
		}
	}
	existing.UpdatedAt = now

	ctx, cancel := l.ctx()
	defer cancel()
	_, err = l.pool.Exec(ctx, `
		UPDATE lead_users SET
			name=$2, phone=$3, address=$4, group_id=$5,
			convert_result=$6, convert_note=$7, signed_at=$8, ended_at=$9,
			period_amount=$10, deposit=$11, convert_by=$12, convert_at=$13,
			updated_at=$14
		WHERE id=$1`,
		existing.ID, existing.Name, existing.Phone, existing.Address, existing.GroupID,
		existing.ConvertResult, existing.ConvertNote, existing.SignedAt, existing.EndedAt,
		existing.PeriodAmount, existing.Deposit, existing.ConvertBy, existing.ConvertAt,
		existing.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return existing, nil
}
