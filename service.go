package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/auth/qrlogin"
	"github.com/gotd/td/telegram/query"
	"github.com/gotd/td/telegram/query/dialogs"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"os"
	"path/filepath"
	"rsc.io/qr"
	"sort"
	"strconv"
	"strings"
	"sync"
	"tgcleaner/internal/core"
	"time"
)

type State struct {
	Phase                 string      `json:"phase"`
	Message               string      `json:"message"`
	Account               string      `json:"account"`
	Version               string      `json:"version"`
	QRImage               string      `json:"qrImage"`
	HasSavedConfig        bool        `json:"hasSavedConfig"`
	HasDefaultCredentials bool        `json:"hasDefaultCredentials"`
	SavedAPIID            int         `json:"savedApiId"`
	Keywords              []string    `json:"keywords"`
	Chats                 []core.Chat `json:"chats"`
}
type savedConfig struct {
	APIID   int    `json:"api_id"`
	APIHash string `json:"api_hash"`
}
type CleanerService struct {
	mu        sync.Mutex
	state     State
	cancel    context.CancelFunc
	connCtx   context.Context
	opCancel  context.CancelFunc
	answer    chan string
	api       *tg.Client
	peers     map[string]*tg.InputPeerUser
	dir       string
	accountID int64
	allow     map[string]bool
	keywords  []string
	cfg       savedConfig
	busy      bool
}

func newCleaner() *CleanerService {
	d, e := os.UserConfigDir()
	if e != nil {
		panic(e)
	}
	d = filepath.Join(d, "TGCleaner")
	if e = os.MkdirAll(d, 0700); e != nil {
		panic(e)
	}
	s := &CleanerService{dir: d, state: State{Phase: "offline", Version: appVersion, Chats: []core.Chat{}}, allow: map[string]bool{}}
	if b, e := os.ReadFile(filepath.Join(d, "whitelist.json")); e == nil {
		if e = json.Unmarshal(b, &s.allow); e != nil {
			panic(e)
		}
		if s.allow == nil {
			s.allow = map[string]bool{}
		}
	} else if !os.IsNotExist(e) {
		panic(e)
	}
	_, _, hasDefault := defaultCredentials()
	s.state.HasDefaultCredentials = hasDefault
	s.loadKeywords()
	s.loadConfig()
	if s.hasSavedSession() {
		if id, hash, err := s.resolveCredentials(0, ""); err == nil {
			s.startConnect(id, hash, "", false, true)
		}
	}
	return s
}
func (s *CleanerService) loadConfig() {
	b, err := os.ReadFile(filepath.Join(s.dir, "config.json"))
	if err != nil {
		return
	}
	var cfg savedConfig
	if json.Unmarshal(b, &cfg) == nil && cfg.APIID > 0 && len(cfg.APIHash) == 32 {
		s.cfg = cfg
		s.state.SavedAPIID = cfg.APIID
		s.state.HasSavedConfig = true
	}
}
func (s *CleanerService) saveConfig(id int, hash string) {
	s.cfg = savedConfig{APIID: id, APIHash: hash}
	s.state.SavedAPIID = id
	s.state.HasSavedConfig = true
	if b, err := json.Marshal(s.cfg); err == nil {
		_ = os.WriteFile(filepath.Join(s.dir, "config.json"), b, 0600)
	}
}
func (s *CleanerService) hasSavedSession() bool {
	if _, _, err := s.resolveCredentials(0, ""); err != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(s.dir, "session.json"))
	return err == nil
}
func (s *CleanerService) resolveCredentials(id int, hash string) (int, string, error) {
	if id <= 0 && hash == "" {
		if s.cfg.APIID > 0 && len(s.cfg.APIHash) == 32 {
			return s.cfg.APIID, s.cfg.APIHash, nil
		}
		if defID, defHash, ok := defaultCredentials(); ok {
			return defID, defHash, nil
		}
	}
	if id <= 0 || len(hash) != 32 {
		return 0, "", errors.New("valid API ID and 32-character API hash required")
	}
	return id, hash, nil
}
func (s *CleanerService) startConnect(id int, hash, phone string, useQR, autoOnly bool) {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.state.Phase = "connecting"
	if autoOnly {
		s.state.Message = "Restoring saved session..."
	} else {
		s.state.Message = "Connecting to Telegram..."
	}
	s.state.QRImage = ""
	s.state.Chats = []core.Chat{}
	s.peers = nil
	go s.run(ctx, id, hash, phone, useQR, autoOnly)
}
func (s *CleanerService) loadKeywords() {
	s.keywords = core.DefaultSuspectKeywords()
	if b, err := os.ReadFile(filepath.Join(s.dir, "keywords.json")); err == nil {
		var list []string
		if json.Unmarshal(b, &list) == nil {
			s.keywords = normalizeKeywords(list)
		}
	}
	s.state.Keywords = append([]string{}, s.keywords...)
}
func normalizeKeywords(words []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(words))
	for _, w := range words {
		k := strings.ToLower(strings.TrimSpace(w))
		if k != "" && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}
func (s *CleanerService) activeKeywords() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.keywords...)
}
func (s *CleanerService) SetKeywords(words []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy {
		return errors.New("busy")
	}
	cleaned := normalizeKeywords(words)
	b, err := json.MarshalIndent(cleaned, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(s.dir, "keywords.json"), b, 0600); err != nil {
		return err
	}
	s.keywords = cleaned
	s.state.Keywords = append([]string{}, cleaned...)
	s.state.Message = fmt.Sprintf("Updated %d keywords. Scan again to apply.", len(cleaned))
	return nil
}
func (s *CleanerService) ResetKeywords() error {
	return s.SetKeywords(core.DefaultSuspectKeywords())
}
func (s *CleanerService) logError(op string, err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	f, e := os.OpenFile(filepath.Join(s.dir, "errors.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if e != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s [%s] %s\n", time.Now().Format(time.RFC3339), op, err.Error())
}
func (s *CleanerService) GetLogs() (string, error) {
	b, err := os.ReadFile(filepath.Join(s.dir, "errors.log"))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > 100 {
		lines = lines[len(lines)-100:]
	}
	return strings.Join(lines, "\n"), nil
}
func (s *CleanerService) ClearLogs() error {
	err := os.Remove(filepath.Join(s.dir, "errors.log"))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func (s *CleanerService) Snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.state
	out.Keywords = append([]string{}, out.Keywords...)
	out.Chats = append([]core.Chat{}, out.Chats...)
	return out
}
func (s *CleanerService) status(p, m string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Phase = p
	s.state.Message = m
}
func (s *CleanerService) Connect(id int, hash, phone string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return errors.New("disconnect first")
	}
	resolvedID, resolvedHash, err := s.resolveCredentials(id, hash)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(phone, "+") {
		return errors.New("international phone required (e.g. +84...)")
	}
	s.saveConfig(resolvedID, resolvedHash)
	s.startConnect(resolvedID, resolvedHash, phone, false, false)
	return nil
}
func (s *CleanerService) ConnectQR(id int, hash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return errors.New("disconnect first")
	}
	resolvedID, resolvedHash, err := s.resolveCredentials(id, hash)
	if err != nil {
		return err
	}
	s.saveConfig(resolvedID, resolvedHash)
	s.startConnect(resolvedID, resolvedHash, "", true, false)
	return nil
}
func (s *CleanerService) Reconnect() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return errors.New("disconnect first")
	}
	if !s.hasSavedSession() {
		return errors.New("no saved session found")
	}
	id, hash, err := s.resolveCredentials(0, "")
	if err != nil {
		return err
	}
	s.startConnect(id, hash, "", false, true)
	return nil
}
func (s *CleanerService) whitelistPath() string {
	if s.accountID != 0 {
		return filepath.Join(s.dir, fmt.Sprintf("whitelist_%d.json", s.accountID))
	}
	return filepath.Join(s.dir, "whitelist.json")
}
func (s *CleanerService) loadWhitelist() {
	allow := map[string]bool{}
	path := s.whitelistPath()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) && s.accountID != 0 {
		// Fallback to legacy global whitelist if per-account file does not exist yet.
		b, err = os.ReadFile(filepath.Join(s.dir, "whitelist.json"))
	}
	if err == nil {
		_ = json.Unmarshal(b, &allow)
	}
	s.allow = allow
}
func (s *CleanerService) run(ctx context.Context, id int, hash, phone string, useQR, autoOnly bool) {
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.opCancel != nil {
			s.opCancel()
			s.opCancel = nil
		}
		s.api = nil
		s.connCtx = nil
		s.cancel = nil
		s.answer = nil
		s.accountID = 0
		s.state.Account = ""
		s.state.QRImage = ""
		s.state.Chats = []core.Chat{}
		s.peers = nil
		if s.state.Phase != "error" && s.state.Phase != "offline" {
			s.state.Phase = "offline"
		}
	}()
	dispatcher := tg.NewUpdateDispatcher()
	loggedIn := qrlogin.OnLoginToken(dispatcher)
	client := telegram.NewClient(id, hash, telegram.Options{
		SessionStorage: &session.FileStorage{Path: filepath.Join(s.dir, "session.json")},
		UpdateHandler:  dispatcher,
	})
	err := client.Run(ctx, func(ctx context.Context) error {
		st, e := client.Auth().Status(ctx)
		if e != nil {
			return e
		}
		if !st.Authorized {
			if autoOnly {
				s.status("offline", "Saved session expired. Please sign in.")
				return nil
			}
			if useQR {
				q := qrlogin.NewQR(client.API(), id, hash, qrlogin.Options{
					Migrate: client.MigrateTo,
					Password: func(ctx context.Context) (string, error) {
						return s.prompt(ctx, "password")
					},
				})
				_, e = q.Auth(ctx, loggedIn, func(_ context.Context, token qrlogin.Token) error {
					code, err := qr.Encode(token.URL(), qr.M)
					if err != nil {
						return err
					}
					s.mu.Lock()
					s.state.Phase = "qr"
					s.state.QRImage = "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG())
					s.state.Message = "Scan QR code in Telegram (Settings → Devices → Link Desktop Device)"
					s.mu.Unlock()
					return nil
				})
				s.mu.Lock()
				s.state.QRImage = ""
				s.mu.Unlock()
				if e != nil {
					return e
				}
			} else {
				if e = client.Auth().IfNecessary(ctx, auth.NewFlow(promptAuth{s, phone}, auth.SendCodeOptions{})); e != nil {
					return e
				}
			}
		}
		me, e := client.Self(ctx)
		if e != nil {
			return e
		}
		s.mu.Lock()
		s.api = client.API()
		s.connCtx = ctx
		s.accountID = me.ID
		s.loadWhitelist()
		s.state.Account = fmt.Sprintf("%s (%d)", me.FirstName, me.ID)
		s.state.Phase = "ready"
		s.state.Message = "Connected"
		s.mu.Unlock()
		<-ctx.Done()
		return nil
	})
	if err != nil && ctx.Err() == nil {
		s.logError("auth_connect", err)
		s.status("error", "Telegram connection/auth failed: "+err.Error())
	}
}
func (s *CleanerService) ServiceShutdown() error {
	return s.Disconnect()
}
func (s *CleanerService) Disconnect() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.opCancel != nil {
		s.opCancel()
	}
	if s.cancel != nil {
		s.cancel()
		s.state.Message = "Disconnected"
	}
	return nil
}
func (s *CleanerService) CancelOperation() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.busy || s.opCancel == nil {
		return errors.New("no operation running")
	}
	s.opCancel()
	s.state.Message = "Cancelling..."
	return nil
}
func (s *CleanerService) Submit(value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answer == nil {
		return errors.New("no pending prompt")
	}
	select {
	case s.answer <- value:
		return nil
	default:
		return errors.New("already submitted")
	}
}
func (s *CleanerService) prompt(ctx context.Context, phase string) (string, error) {
	ch := make(chan string, 1)
	s.mu.Lock()
	s.answer = ch
	s.state.Phase = phase
	s.state.QRImage = ""
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.answer = nil; s.state.Phase = "connecting"; s.mu.Unlock() }()
	select {
	case v := <-ch:
		return v, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

type promptAuth struct {
	s     *CleanerService
	phone string
}

func (a promptAuth) Phone(context.Context) (string, error) { return a.phone, nil }
func (a promptAuth) Code(ctx context.Context, _ *tg.AuthSentCode) (string, error) {
	return a.s.prompt(ctx, "code")
}
func (a promptAuth) Password(ctx context.Context) (string, error) { return a.s.prompt(ctx, "password") }
func (a promptAuth) AcceptTermsOfService(context.Context, tg.HelpTermsOfService) error {
	return errors.New("signup disabled")
}
func (a promptAuth) SignUp(context.Context) (auth.UserInfo, error) {
	return auth.UserInfo{}, errors.New("signup disabled")
}
func (s *CleanerService) begin(timeout time.Duration) (*tg.Client, context.Context, context.CancelFunc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.api == nil || s.connCtx == nil || s.busy || s.state.Phase != "ready" {
		return nil, nil, nil, errors.New("not ready")
	}
	ctx, cancel := context.WithTimeout(s.connCtx, timeout)
	s.busy = true
	s.opCancel = cancel
	return s.api, ctx, cancel, nil
}
func (s *CleanerService) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.busy = false
	s.opCancel = nil
	if s.api != nil {
		s.state.Phase = "ready"
	}
}
func (s *CleanerService) collect(ctx context.Context, api *tg.Client) ([]core.Chat, map[string]*tg.InputPeerUser, error) {
	kw := s.activeKeywords()
	rows := []core.Chat{}
	peers := map[string]*tg.InputPeerUser{}
	for _, folder := range []int{0, 1} {
		err := query.GetDialogs(api).FolderID(folder).ForEach(ctx, func(_ context.Context, e dialogs.Elem) error {
			d, ok := e.Dialog.(*tg.Dialog)
			if !ok {
				return nil
			}
			p, ok := d.Peer.(*tg.PeerUser)
			if !ok {
				return nil
			}
			u, ok := e.Entities.User(p.UserID)
			if !ok {
				return nil
			}
			id := strconv.FormatInt(u.ID, 10)
			if _, ok := peers[id]; ok {
				return nil
			}
			ip, ok := e.Peer.(*tg.InputPeerUser)
			if !ok {
				ip = u.AsInputPeer()
			}
			if ip == nil {
				return nil
			}
			peers[id] = ip
			c := core.Chat{ID: id, Name: strings.TrimSpace(u.FirstName + " " + u.LastName), Username: u.Username, Deleted: u.Deleted, Scam: u.Scam, Fake: u.Fake, Contact: u.Contact, Pinned: d.Pinned, Bot: u.Bot, Self: u.Self, Archived: folder == 1, Protected: s.allow[id]}
			if c.Name == "" {
				c.Name = "Deleted / unnamed account"
			}
			last := ""
			if m, ok := e.Last.(*tg.Message); ok && !m.Out {
				last = m.Message
			}
			rows = append(rows, core.ClassifyMessagesWithKeywords(c, []string{last}, kw))
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	return rows, peers, nil
}
type PreviewMessage struct {
	ID   int    `json:"id"`
	Out  bool   `json:"out"`
	Date int    `json:"date"`
	Text string `json:"text"`
}

func fetchRecentMessages(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, limit int) ([]PreviewMessage, []string, error) {
	res, err := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{Peer: peer, Limit: limit})
	if err != nil {
		return nil, nil, err
	}
	mod, ok := res.AsModified()
	if !ok {
		return nil, nil, nil
	}
	var out []PreviewMessage
	var incoming []string
	for _, mc := range mod.GetMessages() {
		m, ok := mc.(*tg.Message)
		if !ok {
			continue
		}
		text := strings.TrimSpace(m.Message)
		if text == "" {
			continue
		}
		out = append(out, PreviewMessage{ID: m.ID, Out: m.Out, Date: m.Date, Text: text})
		if !m.Out {
			incoming = append(incoming, text)
		}
	}
	return out, incoming, nil
}

func categoryRank(cat string) int {
	switch cat {
	case "deleted":
		return 0
	case "spam":
		return 1
	case "suspect":
		return 2
	case "normal":
		return 3
	case "protected":
		return 4
	default:
		return 5
	}
}

func sortChats(rows []core.Chat) {
	sort.SliceStable(rows, func(i, j int) bool {
		return categoryRank(rows[i].Category) < categoryRank(rows[j].Category)
	})
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func (s *CleanerService) Preview(id string) ([]PreviewMessage, error) {
	s.mu.Lock()
	api := s.api
	connCtx := s.connCtx
	var peer *tg.InputPeerUser
	if s.peers != nil {
		peer = s.peers[id]
	}
	s.mu.Unlock()
	if api == nil || connCtx == nil {
		return nil, errors.New("not ready")
	}
	if peer == nil {
		return nil, errors.New("chat peer not found; scan first")
	}
	ctx, cancel := context.WithTimeout(connCtx, 15*time.Second)
	defer cancel()
	msgs, incoming, err := fetchRecentMessages(ctx, api, peer, 10)
	if err != nil {
		s.logError("preview", err)
		return nil, err
	}
	kw := s.activeKeywords()
	s.mu.Lock()
	for i := range s.state.Chats {
		if s.state.Chats[i].ID == id && s.state.Chats[i].Category == "normal" {
			updated := core.ClassifyMessagesWithKeywords(s.state.Chats[i], incoming, kw)
			if updated.Category == "suspect" {
				s.state.Chats[i] = updated
				sortChats(s.state.Chats)
			}
			break
		}
	}
	s.mu.Unlock()
	return msgs, nil
}

func (s *CleanerService) ScanRecent() error {
	api, ctx, cancel, e := s.begin(10 * time.Minute)
	if e != nil {
		return e
	}
	defer cancel()
	defer s.end()
	s.mu.Lock()
	var targets []core.Chat
	peers := map[string]*tg.InputPeerUser{}
	for _, c := range s.state.Chats {
		if c.Category == "normal" && !c.Contact && !c.Protected && !c.Pinned && !c.Bot && !c.Self {
			if p := s.peers[c.ID]; p != nil {
				targets = append(targets, c)
				peers[c.ID] = p
			}
		}
	}
	s.mu.Unlock()
	s.status("scanning", fmt.Sprintf("Checking last 10 messages across %d non-contact chats", len(targets)))
	kw := s.activeKeywords()
	flagged := 0
	for i, c := range targets {
		if ctx.Err() != nil {
			s.status("scanning", "Recent message scan cancelled")
			return ctx.Err()
		}
		var incoming []string
		err := s.withFloodWait(ctx, "scanning", func() error {
			var err error
			_, incoming, err = fetchRecentMessages(ctx, api, peers[c.ID], 10)
			return err
		})
		if err != nil {
			if ctx.Err() != nil {
				s.status("scanning", "Recent message scan cancelled")
			} else {
				s.logError("scan_recent", err)
				s.status("scanning", "Recent message scan failed")
			}
			return err
		}
		updated := core.ClassifyMessagesWithKeywords(c, incoming, kw)
		if updated.Category == "suspect" {
			flagged++
			s.mu.Lock()
			for idx := range s.state.Chats {
				if s.state.Chats[idx].ID == c.ID {
					s.state.Chats[idx] = updated
					break
				}
			}
			sortChats(s.state.Chats)
			s.mu.Unlock()
		}
		if i%10 == 9 {
			s.status("scanning", fmt.Sprintf("Checked %d/%d chats (%d suspect)", i+1, len(targets), flagged))
		}
		if err := sleepCtx(ctx, 300*time.Millisecond); err != nil {
			s.status("scanning", "Recent message scan cancelled")
			return err
		}
	}
	s.status("scanning", fmt.Sprintf("Checked last 10 messages: %d suspect found", flagged))
	return nil
}

func (s *CleanerService) Scan() error {
	api, ctx, cancel, e := s.begin(5 * time.Minute)
	if e != nil {
		return e
	}
	defer cancel()
	defer s.end()
	s.status("scanning", "Scanning main and archived chats")
	var rows []core.Chat
	var peers map[string]*tg.InputPeerUser
	e = s.withFloodWait(ctx, "scanning", func() error {
		var err error
		rows, peers, err = s.collect(ctx, api)
		return err
	})
	if e != nil {
		if ctx.Err() != nil {
			s.status("scanning", "Scan cancelled")
		} else {
			s.logError("scan", e)
			s.status("scanning", "Scan failed")
		}
		return e
	}
	sortChats(rows)
	s.mu.Lock()
	s.state.Chats = rows
	s.peers = peers
	s.state.Message = fmt.Sprintf("%d private chats scanned", len(rows))
	s.mu.Unlock()
	return nil
}
func (s *CleanerService) Protect(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy {
		return errors.New("busy")
	}
	for _, id := range ids {
		s.allow[id] = true
	}
	b, e := json.MarshalIndent(s.allow, "", "  ")
	if e != nil {
		return e
	}
	if e = os.WriteFile(s.whitelistPath(), b, 0600); e != nil {
		return e
	}
	for i := range s.state.Chats {
		if s.allow[s.state.Chats[i].ID] {
			s.state.Chats[i].Protected = true
			s.state.Chats[i].Category = "protected"
			s.state.Chats[i].Reason = ""
		}
	}
	return nil
}
func (s *CleanerService) withFloodWait(ctx context.Context, phase string, fn func() error) error {
	for {
		err := fn()
		if err == nil {
			return nil
		}
		d, ok := tgerr.AsFloodWait(err)
		if !ok {
			return err
		}
		wait := d + time.Second
		s.status(phase, fmt.Sprintf("Rate limited by Telegram, waiting %s", wait.Round(time.Second)))
		if err := sleepCtx(ctx, wait); err != nil {
			return err
		}
	}
}
func (s *CleanerService) Clean(ids []string, block bool, confirm string) error {
	if confirm != "DELETE" || len(ids) == 0 {
		return errors.New("explicit confirmation required")
	}
	timeout := 30 * time.Minute
	if est := time.Duration(len(ids)) * 5 * time.Second; est > timeout {
		timeout = est
	}
	api, ctx, cancel, e := s.begin(timeout)
	if e != nil {
		return e
	}
	defer cancel()
	defer s.end()
	s.status("cleaning", "Rechecking chat flags")
	var rows []core.Chat
	var peers map[string]*tg.InputPeerUser
	e = s.withFloodWait(ctx, "cleaning", func() error {
		var err error
		rows, peers, err = s.collect(ctx, api)
		return err
	})
	if e != nil {
		if ctx.Err() != nil {
			s.status("cleaning", "Clean cancelled")
		} else {
			s.logError("clean_recheck", e)
			s.status("cleaning", "Clean failed while rechecking")
		}
		return e
	}
	wanted := map[string]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	kw := s.activeKeywords()
	var targets []core.Chat
	for _, r := range rows {
		if !wanted[r.ID] {
			continue
		}
		if !core.Eligible(r) {
			if !r.Protected && !r.Pinned && !r.Bot && !r.Self && !r.Contact && peers[r.ID] != nil {
				var incoming []string
				err := s.withFloodWait(ctx, "cleaning", func() error {
					var err error
					_, incoming, err = fetchRecentMessages(ctx, api, peers[r.ID], 10)
					return err
				})
				if err != nil {
					s.status("cleaning", "Clean failed while rechecking messages")
					return err
				}
				updated := core.ClassifyMessagesWithKeywords(r, incoming, kw)
				if core.Eligible(updated) {
					targets = append(targets, updated)
					if err := sleepCtx(ctx, 250*time.Millisecond); err != nil {
						s.status("cleaning", "Clean cancelled")
						return err
					}
					continue
				}
			}
			s.status("cleaning", "Clean aborted: selection no longer eligible")
			return fmt.Errorf("chat %s is no longer eligible", r.ID)
		}
		targets = append(targets, r)
	}
	f, e := os.OpenFile(filepath.Join(s.dir, "audit.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if e != nil {
		s.status("cleaning", "Failed to open audit log")
		return e
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	failAudit := func(id string, err error) {
		s.logError("clean", err)
		_ = enc.Encode(map[string]any{"id": id, "status": "failed", "error": err.Error(), "time": time.Now()})
		if ctx.Err() != nil {
			s.status("cleaning", "Clean cancelled")
		} else {
			s.status("cleaning", "Clean stopped on error")
		}
	}
	for idx, r := range targets {
		p := peers[r.ID]
		s.status("cleaning", fmt.Sprintf("Deleting %d/%d: %s (%s)", idx+1, len(targets), r.Name, r.ID))
		if e = enc.Encode(map[string]any{"id": r.ID, "status": "started", "time": time.Now()}); e != nil {
			return e
		}
		if block && !r.Deleted {
			e = s.withFloodWait(ctx, "cleaning", func() error {
				_, err := api.ContactsBlock(ctx, &tg.ContactsBlockRequest{ID: p})
				return err
			})
			if e != nil {
				failAudit(r.ID, e)
				return e
			}
			if e = sleepCtx(ctx, 500*time.Millisecond); e != nil {
				failAudit(r.ID, e)
				return e
			}
		}
		for {
			var res *tg.MessagesAffectedHistory
			e = s.withFloodWait(ctx, "cleaning", func() error {
				var err error
				res, err = api.MessagesDeleteHistory(ctx, &tg.MessagesDeleteHistoryRequest{Peer: p, MaxID: 0, Revoke: false, JustClear: false})
				return err
			})
			if e != nil {
				failAudit(r.ID, e)
				return e
			}
			if res.Offset == 0 {
				break
			}
			if e = sleepCtx(ctx, 2*time.Second); e != nil {
				failAudit(r.ID, e)
				return e
			}
		}
		if e = enc.Encode(map[string]any{"id": r.ID, "status": "deleted", "time": time.Now()}); e != nil {
			return e
		}
		s.mu.Lock()
		delete(s.peers, r.ID)
		for i, c := range s.state.Chats {
			if c.ID == r.ID {
				s.state.Chats = append(s.state.Chats[:i], s.state.Chats[i+1:]...)
				break
			}
		}
		s.mu.Unlock()
		if idx < len(targets)-1 {
			if e = sleepCtx(ctx, 2*time.Second); e != nil {
				s.status("cleaning", "Clean cancelled")
				return e
			}
		}
	}
	s.status("cleaning", fmt.Sprintf("Completed (%d deleted). Scan again to verify.", len(targets)))
	return nil
}
