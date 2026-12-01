package models

import (
	"time"
)

type User struct {
	ID           string    `json:"id" bson:"_id,omitempty"`
	Email        string    `json:"email" bson:"email"`
	AccessToken  string    `json:"-" bson:"accessToken"`
	RefreshToken string    `json:"-" bson:"refreshToken"`
	TokenExpiry  time.Time `json:"-" bson:"tokenExpiry"`
	PasswordHash string    `json:"-" bson:"passwordHash,omitempty"`
	// Billing. Plan is "free" (default/empty) or "pro".
	Plan                 string    `json:"plan" bson:"plan,omitempty"`
	StripeCustomerID     string    `json:"-" bson:"stripeCustomerId,omitempty"`
	StripeSubscriptionID string    `json:"-" bson:"stripeSubscriptionId,omitempty"`
	PlanUpdatedAt        time.Time `json:"-" bson:"planUpdatedAt,omitempty"`
	// AutoApplyRules, when true, runs the user's deterministic sorting rules
	// automatically over every freshly synced inbox: no extra click, no AI, no
	// quota. Off by default so syncing never mutates Gmail unexpectedly.
	AutoApplyRules bool `json:"autoApplyRules" bson:"autoApplyRules,omitempty"`
	// AutoApplyRulesSince is when AutoApplyRules was last turned on (from
	// off). Over IMAP a sync applies the rules on its own only to the mails
	// received after it and after the mailbox was connected: the ones already
	// in the inbox are "Appliquer maintenant"'s. Zero when it was turned on
	// before Mailsorter stamped it.
	AutoApplyRulesSince time.Time `json:"-" bson:"autoApplyRulesSince,omitempty"`
	// AutoSyncEnabled, when true, lets a background scheduler periodically sync the
	// user's inbox (and, if AutoApplyRules is on, run their rules) with no manual
	// click, the hands-free path to "Inbox Zero, forever". LastAutoSyncAt stamps
	// the last run so the scheduler honors a minimum interval between syncs.
	// Off by default so Mailsorter never touches Gmail unprompted.
	AutoSyncEnabled bool      `json:"autoSyncEnabled" bson:"autoSyncEnabled,omitempty"`
	LastAutoSyncAt  time.Time `json:"-" bson:"lastAutoSyncAt,omitempty"`
	// Daily digest. When DigestEnabled is true, a background scheduler emails a
	// recap of the last 7 days once a day at DigestHourUTC (0-23, UTC; nil
	// when the user never picked one, which means the server default).
	// DigestLastSentAt stamps the last attempt so we send at most once per day.
	DigestEnabled    bool      `json:"digestEnabled" bson:"digestEnabled,omitempty"`
	DigestHourUTC    *int      `json:"digestHourUTC,omitempty" bson:"digestHourUTC,omitempty"`
	DigestLastSentAt time.Time `json:"-" bson:"digestLastSentAt,omitempty"`
	CreatedAt        time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt" bson:"updatedAt"`
}

// UserSettings is the user-tunable subset of the account, exposed via
// GET/PUT /api/account/settings.
type UserSettings struct {
	AutoApplyRules  bool `json:"autoApplyRules"`
	AutoSyncEnabled bool `json:"autoSyncEnabled"`
	DigestEnabled   bool `json:"digestEnabled"`
	DigestHourUTC   int  `json:"digestHourUTC"`
	// RetentionDays is how long the copies of mails out of the inbox, the
	// history and the AI's analyses are kept: 0 (always, the default), 30, 90
	// or 365 (internal/retention).
	RetentionDays int `json:"retentionDays"`
}

// SettingsUpdate is the request body for PUT /api/account/settings. Every field
// is a pointer so the server can tell "set this to false" apart from "field not
// sent" and merge only what the client included, letting different screens
// (the Rules toggle, the digest card) update their own setting without
// clobbering the others.
type SettingsUpdate struct {
	AutoApplyRules  *bool `json:"autoApplyRules"`
	AutoSyncEnabled *bool `json:"autoSyncEnabled"`
	DigestEnabled   *bool `json:"digestEnabled"`
	DigestHourUTC   *int  `json:"digestHourUTC"`
	RetentionDays   *int  `json:"retentionDays"`
}

type Email struct {
	ID        string   `json:"id" bson:"_id,omitempty"`
	MessageID string   `json:"messageId" bson:"messageId"`
	UserID    string   `json:"userId" bson:"userId"`
	ThreadID  string   `json:"threadId" bson:"threadId"`
	From      string   `json:"from" bson:"from"`
	To        []string `json:"to" bson:"to"`
	Subject   string   `json:"subject" bson:"subject"`
	Body      string   `json:"body" bson:"body"`
	Snippet   string   `json:"snippet" bson:"snippet"`
	LabelIDs  []string `json:"labelIds" bson:"labelIds"`
	// Folder is the mailbox the message lives in, and it is set only on the
	// IMAP transport, where it is half of the message's identity: a UID means
	// nothing without the folder it is a UID in. Empty on the Gmail API, whose
	// message ids name a message on the account.
	Folder string `json:"folder,omitempty" bson:"folder,omitempty"`
	// HeaderMessageID is the message's Message-ID header, set on the IMAP
	// transport: the one name a message keeps when it moves to another folder
	// and gets a new UID there, used to find it again when the server does not
	// say where it landed.
	HeaderMessageID string    `json:"-" bson:"headerMessageId,omitempty"`
	ReceivedDate    time.Time `json:"receivedDate" bson:"receivedDate"`
	IsRead          bool      `json:"isRead" bson:"isRead"`
	// Generation is the mailbox a row of the IMAP copy belongs to: the _id of
	// the mail_accounts row it was read through (see api/generation.go).
	// Every read of the copy asks for the generation connected now, and every
	// write carries the one its operation opened, so what an operation on a
	// mailbox since replaced writes is never read. Empty on the Gmail API.
	Generation string `json:"-" bson:"generation,omitempty"`
	// IsStarred is the star ("Favori"), set on the IMAP transport only, where
	// it is the \Flagged flag; over the Gmail API the star is the STARRED
	// label in LabelIDs. Omitted from JSON when false, and that is
	// load-bearing: the reader reads `isStarred ?? labelIds.includes('STARRED')`,
	// and a false sent with every Gmail message would hide its star. Stored even
	// when false, so a star taken off clears the stored one.
	IsStarred bool `json:"isStarred,omitempty" bson:"isStarred"`
	// SizeEstimate is the size of the whole message in bytes (RFC822.SIZE) and
	// HasAttachments whether it carries a file, both set on the IMAP transport
	// only, by the sync (see syncInboxIMAP), which stores false too once it has
	// read the structure: a stored message without hasAttachments has not been
	// read for it yet. Both are omitted when empty here, so writing a message
	// back from a listing or from the reader, which do not read them, never
	// erases what the sync stored.
	SizeEstimate   int64 `json:"sizeEstimate,omitempty" bson:"sizeEstimate,omitempty"`
	HasAttachments bool  `json:"hasAttachments,omitempty" bson:"hasAttachments,omitempty"`
	// HasAttachmentsRule is the version of the rule HasAttachments was read
	// with (attachment.WithoutHTMLVersion), stored beside it by the sync. A
	// row without the current one is read again: the filter follows the
	// rule, not the one it was first counted with.
	HasAttachmentsRule int `json:"-" bson:"hasAttachmentsRule,omitempty"`
	// Unsubscribe affordances parsed from RFC 2369 / RFC 8058 headers.
	UnsubURL      string    `json:"unsubUrl,omitempty" bson:"unsubUrl,omitempty"`
	UnsubMailto   string    `json:"unsubMailto,omitempty" bson:"unsubMailto,omitempty"`
	UnsubOneClick bool      `json:"unsubOneClick,omitempty" bson:"unsubOneClick,omitempty"`
	CreatedAt     time.Time `json:"createdAt" bson:"createdAt"`

	// SenderAddress is the sender's address as the server reads it out of
	// From (protect.Address: never one in the display name, "" when From does
	// not read as one address). Set on the way out of a listing and the
	// reader, for the screens to group, show and make rules by; never stored.
	SenderAddress string `json:"senderAddress,omitempty" bson:"-"`
	// SenderLabel is what the list shows for the sender (protect.Label).
	// Set with SenderAddress; never stored.
	SenderLabel string `json:"senderLabel,omitempty" bson:"-"`
	// SenderLabelIsAddress says SenderLabel is the sender's address, not a
	// name (protect.LabelOf): the screen lays it out so its domain is never
	// cut. Set with it; never stored.
	SenderLabelIsAddress bool `json:"senderLabelIsAddress,omitempty" bson:"-"`
	// SenderAddressShown is SenderAddress as the reader shows it under the
	// name (protect.ShownAddress: what would not show, or would move what
	// follows, made visible). Set with SenderAddress; never stored.
	SenderAddressShown string `json:"senderAddressShown,omitempty" bson:"-"`
}

// RegisterRequest is the body for POST /api/auth/register.
type RegisterRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginRequest is the body for POST /api/auth/login.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type AuthResponse struct {
	AuthURL string `json:"authUrl"`
}

type TokenResponse struct {
	AccessToken string `json:"accessToken"`
	UserEmail   string `json:"userEmail"`
}

// GmailConfig is the legacy stored form of the Gmail API credentials, kept
// read-only for instances configured before they moved to environment
// variables. Nothing writes it anymore and it is never exposed over HTTP; see
// cmd/server/main.go for the boot-time fallback that still reads it.
type GmailConfig struct {
	ID                    string    `json:"id" bson:"_id,omitempty"`
	ClientID              string    `json:"clientId" bson:"clientId"`
	ClientSecretEncrypted string    `json:"-" bson:"clientSecretEncrypted"`
	RedirectURL           string    `json:"redirectUrl" bson:"redirectUrl"`
	IsConfigured          bool      `json:"isConfigured" bson:"isConfigured"`
	CreatedAt             time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt" bson:"updatedAt"`
}

// InstanceStatus is returned by GET /api/config/status.
//
// It is the only thing a logged-out visitor learns about the deployment: is it
// wired up to Gmail at all, and is paid checkout open. BillingOn is what lets
// the pricing page decide between a real "upgrade" button and the waitlist,
// before the visitor has any account.
type InstanceStatus struct {
	IsConfigured bool `json:"isConfigured"`
	// MailboxSignIn says whether this instance can sign someone in with an
	// address and an app password. It is the SECOND door, and the SPA needs it
	// at boot for the same reason it needs IsConfigured: an instance with no
	// Google credentials is not unusable any more, it is an instance where the
	// only way in is a mailbox. Gating the whole app on IsConfigured alone sent
	// every hosted visitor to a setup screen telling them to create a Google
	// Cloud project, which that edition can never use.
	MailboxSignIn bool `json:"mailboxSignIn"`
	// PasswordReset says whether "Mot de passe oublié ?" is offered: the
	// instance has a sending server of its own (SMTP_* env vars).
	PasswordReset bool `json:"passwordReset"`
	BillingOn     bool `json:"billingOn"`
	// Edition is "self-hosted" or "hosted". The SPA needs it at boot, before
	// any login, because it decides which mailbox providers exist and whether
	// there is anything to bill at all. It is the one place the frontend learns
	// the edition: nothing in React hardcodes it.
	Edition string `json:"edition"`
	// UITheme is "hotel" or "classic", from UI_THEME. It picks the look the SPA
	// renders, landing and dashboard, at runtime, so the opinionated theme can
	// be unplugged by changing one variable and restarting the backend, without
	// a rebuild.
	UITheme string `json:"uiTheme"`
}

// ============================================
// Deterministic Sorting Rules
// ============================================

// RuleCondition is a single predicate evaluated against an email field.
// Field is one of: from, subject, snippet, to, body.
// Operator is one of: contains, equals, startsWith, endsWith, regex,
// notContains, notEquals, and the temporal olderThan / newerThan (Value is an
// age in days compared against the email's received date).
type RuleCondition struct {
	Field    string `json:"field" bson:"field"`
	Operator string `json:"operator" bson:"operator"`
	Value    string `json:"value" bson:"value"`
	// ValueShown is Value as the rules screen shows it (an address in its
	// shown form, protect.ShownAddress; other text with what hides made
	// visible, protect.ShownText). Set on the way out of GET /api/rules,
	// never stored.
	ValueShown string `json:"valueShown,omitempty" bson:"-"`
}

// RuleAction is a single thing a rule does to a matching email. A rule can
// carry several actions (e.g. label "Newsletters" AND archive), applied in
// order: the canonical newsletter cleanup that a single action couldn't express.
type RuleAction struct {
	Type      string `json:"type" bson:"type"`                               // archive, trash, label, markRead, star
	LabelName string `json:"labelName,omitempty" bson:"labelName,omitempty"` // required when Type == "label"
}

// SortingRule is a deterministic, AI-free triage rule. When its conditions
// match an email, its action(s) are applied directly via Gmail: no model call,
// no quota consumed. Rules run before the AI so users can encode the obvious
// cases once and have them handled instantly and predictably.
//
// Actions carries the ordered list of actions a rule performs. The legacy
// Action/LabelName pair is kept for backward compatibility: rules created before
// multi-action (and the one-click sender rules) populate it instead, and it
// always mirrors the primary (first) action so older readers still work.
type SortingRule struct {
	ID     string `json:"id" bson:"_id,omitempty"`
	UserID string `json:"userId" bson:"userId"`
	Name   string `json:"name" bson:"name"`
	// NameShown is Name as the screens show it, deduced from the rule
	// (api.shownRuleName): a name that is "Expéditeur : " and the raw value
	// of one of its conditions on the sender shows that value through
	// protect.ShownAddress, the rest through protect.ShownText. Set on the
	// way out of GET /api/rules and "Dupliquer" (the preview's counts carry
	// it as ruleNameShown), never stored.
	NameShown    string          `json:"nameShown,omitempty" bson:"-"`
	Enabled      bool            `json:"enabled" bson:"enabled"`
	MatchAll     bool            `json:"matchAll" bson:"matchAll"` // true = AND all conditions, false = OR any
	Conditions   []RuleCondition `json:"conditions" bson:"conditions"`
	Action       string          `json:"action" bson:"action"` // primary action (mirrors Actions[0])
	LabelName    string          `json:"labelName,omitempty" bson:"labelName,omitempty"`
	Actions      []RuleAction    `json:"actions,omitempty" bson:"actions,omitempty"` // full ordered action list
	Priority     int             `json:"priority" bson:"priority"`                   // lower runs first
	AppliedCount int             `json:"appliedCount" bson:"appliedCount"`
	CreatedAt    time.Time       `json:"createdAt" bson:"createdAt"`
	UpdatedAt    time.Time       `json:"updatedAt" bson:"updatedAt"`
}

// SortingRuleInput is the request body for creating/updating a rule. A client
// may send either the multi-action Actions list or the legacy Action/LabelName
// pair; the server normalizes one into the other.
type SortingRuleInput struct {
	Name       string          `json:"name"`
	Enabled    bool            `json:"enabled"`
	MatchAll   bool            `json:"matchAll"`
	Conditions []RuleCondition `json:"conditions"`
	Action     string          `json:"action"`
	LabelName  string          `json:"labelName"`
	Actions    []RuleAction    `json:"actions"`
	Priority   int             `json:"priority"`
}

// CreateSenderRuleRequest is the request body for POST /api/senders/rule. It
// turns the "learn once, apply forever" promise into a concrete deterministic
// rule: every future email whose From contains SenderEmail gets Action.
type CreateSenderRuleRequest struct {
	SenderEmail string `json:"senderEmail"`
	Action      string `json:"action"`    // archive, trash, label, markRead, star
	LabelName   string `json:"labelName"` // required when Action == "label"
}

// ============================================
// Protected senders (VIP safety net)
// ============================================

// ProtectedSender shields a sender from automated destructive triage. While a
// sender (a full address or a whole domain) is protected, no automated pass
// (AI suggestion, deterministic rule, sender auto-pilot or bulk action) may
// archive, trash or delete their emails. Non-destructive actions (label, star,
// mark read) are unaffected, and the user can still act manually.
type ProtectedSender struct {
	ID        string    `json:"id" bson:"_id,omitempty"`
	UserID    string    `json:"userId" bson:"userId"`
	Value     string    `json:"value" bson:"value"` // normalized address or domain
	Kind      string    `json:"kind" bson:"kind"`   // "address" | "domain"
	Note      string    `json:"note,omitempty" bson:"note,omitempty"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	// ValueShown is Value as the settings show it (protect.ShownEntry); set
	// on the way out, never stored.
	ValueShown string `json:"valueShown,omitempty" bson:"-"`
}

// ProtectedSenderInput is the request body for POST /api/protected.
type ProtectedSenderInput struct {
	Value string `json:"value"`
	Note  string `json:"note"`
	// FromMail says Value is the From header of a mail ("Protéger" in the
	// reader): the sender's address is read out of it exactly
	// (protect.EntryFromMail), rather than normalized as a typed entry.
	FromMail bool `json:"fromMail,omitempty"`
}

// ============================================
// Snooze ("Reporter")
// ============================================

// Snooze records an email pulled out of the inbox until WakeAt, when it is
// brought back (marked unread). It is keyed by (userId, messageId) while
// scheduled so a message is only snoozed once at a time.
type Snooze struct {
	ID        string    `json:"id" bson:"_id,omitempty"`
	UserID    string    `json:"userId" bson:"userId"`
	MessageID string    `json:"messageId" bson:"messageId"`
	ThreadID  string    `json:"threadId,omitempty" bson:"threadId,omitempty"`
	From      string    `json:"from" bson:"from"`
	Subject   string    `json:"subject" bson:"subject"`
	WakeAt    time.Time `json:"wakeAt" bson:"wakeAt"`
	Status    string    `json:"status" bson:"status"` // snooze.Status*: "scheduled", "done", "cancelled", "failed"
	Attempts  int       `json:"attempts,omitempty" bson:"attempts,omitempty"`
	// Where the mail waits, set on the IMAP transport only (over the Gmail
	// API a reported message keeps its id and its place): the folder it was
	// moved into, "Plus tard", by the server's name for it; its number there;
	// and its Message-ID header, which finds it again when that number is
	// unknown or no longer names it. MessageID stays the number it had in the
	// inbox, which the stored copy and the history know it by. The wake moves
	// it back from here, whether or not the stored copy still remembers the
	// move.
	Folder          string    `json:"-" bson:"folder,omitempty"`
	FolderUID       string    `json:"-" bson:"folderUid,omitempty"`
	HeaderMessageID string    `json:"-" bson:"headerMessageId,omitempty"`
	CreatedAt       time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt" bson:"updatedAt"`
	// Generation is the mailbox the report was made on (see
	// Email.Generation), empty on the Gmail API: only that mailbox's hour,
	// "Réactiver" or "Annuler" brings it back, and it is listed only while
	// that mailbox is connected.
	Generation string `json:"-" bson:"generation,omitempty"`

	// SenderLabel is what "Plus tard" shows for the sender (protect.Label),
	// set on the way out; never stored.
	SenderLabel string `json:"senderLabel,omitempty" bson:"-"`
	// SenderLabelIsAddress says SenderLabel is the sender's address, not a
	// name (protect.LabelOf): the screen lays it out so its domain is never
	// cut. Set with it; never stored.
	SenderLabelIsAddress bool `json:"senderLabelIsAddress,omitempty" bson:"-"`
}

// MailAccount is the mailbox a user connected, and how to reach it again.
//
// One per user for now: there is no account entity in Mailsorter (the email
// address IS the userId), so a second mailbox has nowhere to hang. The
// collection is keyed and uniquely indexed on userId, which is the smallest
// shape that works today and the natural place to grow when multi-account
// arrives.
//
// Secret is the app password, sealed with AES-256-GCM by api/mail_accounts.go.
// Its `json:"-"` is load-bearing: this struct is returned by GET /api/mailbox,
// and a tag change would put a credential on the wire. The tag is enforced by a
// test, not by attention.
//
// SMTPHost, SMTPPort and SMTPTLS are the mailbox's sending server, where the
// daily recap leaves from, recorded at connect time from the same catalog
// route as Host, Port and TLS. A row connected before they were recorded has
// none of them, and the catalog answers for it (provider.SendingServer).
type MailAccount struct {
	ID        string    `json:"id,omitempty" bson:"_id,omitempty"`
	UserID    string    `json:"-" bson:"userId"`
	Provider  string    `json:"provider" bson:"provider"`
	Transport string    `json:"transport" bson:"transport"`
	Username  string    `json:"username" bson:"username"`
	Secret    string    `json:"-" bson:"secret"`
	Host      string    `json:"host" bson:"host"`
	Port      int       `json:"port" bson:"port"`
	TLS       string    `json:"tls" bson:"tls"`
	SMTPHost  string    `json:"smtpHost,omitempty" bson:"smtpHost,omitempty"`
	SMTPPort  int       `json:"smtpPort,omitempty" bson:"smtpPort,omitempty"`
	SMTPTLS   string    `json:"smtpTls,omitempty" bson:"smtpTls,omitempty"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" bson:"updatedAt"`
	// FirstSyncedAt is when Mailsorter first synced this mailbox (IMAP). The
	// very first sync of a mailbox judges no mail as one that arrives,
	// whatever its date: the mail server's clock and Mailsorter's may differ.
	// Another mailbox connected in its place has a row of its own.
	FirstSyncedAt time.Time `json:"-" bson:"firstSyncedAt,omitempty"`
	// RulesGivenUp counts the mails the rules gave up on at this mailbox's
	// syncs (after three tries) that the screen has not been told of yet: a
	// sync from the screen tells it once and clears it, so one given up by a
	// background sync is not lost, and one of a mailbox since replaced is not
	// told about the next.
	RulesGivenUp int `json:"-" bson:"rulesGivenUp,omitempty"`
}

// ConnectMailboxRequest is the body of POST /api/mailbox/connect. The provider,
// host, port and TLS mode are NOT taken from the client: they are resolved from
// the address against internal/provider, so a caller cannot point the server at
// a host of their choosing.
type ConnectMailboxRequest struct {
	Address  string `json:"address"`
	Password string `json:"password"`
}

// MailboxPasswordRequest is the body for PUT /api/mailbox/password: the new
// app password of the mailbox already connected, and nothing else (not even
// its address: the mailbox is the one on file).
type MailboxPasswordRequest struct {
	Password string `json:"password"`
}

// SnoozeRequest is the request body for POST /api/emails/snooze. Either Preset
// (resolved server-side) or an explicit WakeAt (RFC 3339) must be provided.
type SnoozeRequest struct {
	MessageID string    `json:"messageId"`
	Preset    string    `json:"preset"`
	WakeAt    time.Time `json:"wakeAt"`
}

// BatchSnoozeRequest is the request body for POST /api/emails/batch-snooze: the
// same preset-or-timestamp choice as SnoozeRequest, applied to a whole
// selection so one wake time covers every message in it.
type BatchSnoozeRequest struct {
	MessageIDs []string  `json:"messageIds"`
	Preset     string    `json:"preset"`
	WakeAt     time.Time `json:"wakeAt"`
}

// ============================================
// Saved searches
// ============================================

// SavedSearch is a Gmail query the user kept, so a filter they worked out once
// becomes a chip they click. Key is the normalized query (see internal/search):
// it is the identity of the shortcut, so re-saving the same query renames the
// existing chip instead of growing a second, identical one.
type SavedSearch struct {
	ID        string    `json:"id" bson:"_id,omitempty"`
	UserID    string    `json:"userId" bson:"userId"`
	Name      string    `json:"name" bson:"name"`
	Query     string    `json:"query" bson:"query"`
	Key       string    `json:"-" bson:"key"`
	UsedCount int       `json:"usedCount" bson:"usedCount,omitempty"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" bson:"updatedAt"`
}

// SavedSearchInput is the request body for POST /api/searches.
type SavedSearchInput struct {
	Name  string `json:"name"`
	Query string `json:"query"`
}

// ============================================
// Action ledger (audit / activity)
// ============================================

// ActionLog is one append-only entry in the action ledger. Every mutating Gmail
// action Mailsorter performs is recorded here with its originating Source, which
// powers a truthful activity recap independent of what the client observed.
type ActionLog struct {
	ID        string `json:"id" bson:"_id,omitempty"`
	UserID    string `json:"userId" bson:"userId"`
	MessageID string `json:"messageId" bson:"messageId"`
	Action    string `json:"action" bson:"action"`
	Source    string `json:"source" bson:"source"` // direct, rule, ai, ai-auto, bulk, snooze, unsubscribe, undo
	// Subject and From identify the message the action was performed on. A ledger
	// that only says "archived at 14:32" tells the user nothing, so the human
	// identity of the email is captured at write time when the caller already
	// holds it, and resolved from the emails collection at read time otherwise.
	Subject string `json:"subject,omitempty" bson:"subject,omitempty"`
	From    string `json:"from,omitempty" bson:"from,omitempty"`
	// LabelName is where a "label" entry filed the mail, so the history can
	// say it: the label, or over IMAP the folder that stands for it. Absent
	// on every other action, and on entries a path wrote without it.
	LabelName string `json:"labelName,omitempty" bson:"labelName,omitempty"`
	// Undone is set when the user reverses this entry from the action history
	// (e.g. un-archiving a mail a rule archived). UndoneAt stamps when.
	Undone   bool      `json:"undone,omitempty" bson:"undone,omitempty"`
	UndoneAt time.Time `json:"undoneAt,omitempty" bson:"undoneAt,omitempty"`
	// Generation is the mailbox the action was done on (see Email.Generation),
	// empty on the Gmail API. "Annuler" only acts on an entry of the mailbox
	// connected now: on another, its message number names, from then on, a
	// mail of the mailbox connected since.
	Generation string    `json:"-" bson:"generation,omitempty"`
	CreatedAt  time.Time `json:"createdAt" bson:"createdAt"`

	// SenderLabel is what the history shows for the sender (protect.Label),
	// set on the way out; never stored.
	SenderLabel string `json:"senderLabel,omitempty" bson:"-"`
	// SenderLabelIsAddress says SenderLabel is the sender's address, not a
	// name (protect.LabelOf): the screen lays it out so its domain is never
	// cut. Set with it; never stored.
	SenderLabelIsAddress bool `json:"senderLabelIsAddress,omitempty" bson:"-"`
	// SenderAddressShown is the sender's address as the history shows it in
	// its tooltip (protect.ShownAddress); set on the way out, never stored.
	SenderAddressShown string `json:"senderAddressShown,omitempty" bson:"-"`
}

// ============================================
// AI Sorting Models
// ============================================

// AISuggestion represents an AI-generated suggestion for an email
type AISuggestion struct {
	ID         string    `json:"id" bson:"_id,omitempty"`
	UserID     string    `json:"userId" bson:"userId"`
	EmailID    string    `json:"emailId" bson:"emailId"`       // Gmail message ID
	Action     string    `json:"action" bson:"action"`         // "archive", "delete", "label", "keep"
	LabelName  string    `json:"labelName" bson:"labelName"`   // Suggested label (if action = "label")
	LabelID    string    `json:"labelId" bson:"labelId"`       // Gmail label ID (after creation/matching)
	Confidence float64   `json:"confidence" bson:"confidence"` // 0.0 to 1.0
	Reasoning  string    `json:"reasoning" bson:"reasoning"`   // AI explanation
	Status     string    `json:"status" bson:"status"`         // "pending", "applied", "rejected", "moot" (the mail left the inbox some other way)
	CreatedAt  time.Time `json:"createdAt" bson:"createdAt"`
	AppliedAt  time.Time `json:"appliedAt,omitempty" bson:"appliedAt,omitempty"`
	// Generation is the mailbox the proposal is about (see Email.Generation),
	// empty on the Gmail API: only the one connected now lists or applies it.
	Generation string `json:"-" bson:"generation,omitempty"`
}

// SenderPreference stores learned preferences for a specific sender
type SenderPreference struct {
	ID            string    `json:"id" bson:"_id,omitempty"`
	UserID        string    `json:"userId" bson:"userId"`
	SenderEmail   string    `json:"senderEmail" bson:"senderEmail"`     // Full email or domain
	SenderDomain  string    `json:"senderDomain" bson:"senderDomain"`   // Extracted domain
	SenderName    string    `json:"senderName" bson:"senderName"`       // Display name
	AutoApply     bool      `json:"autoApply" bson:"autoApply"`         // Auto-apply suggestions?
	DefaultAction string    `json:"defaultAction" bson:"defaultAction"` // Default action for this sender
	DefaultLabel  string    `json:"defaultLabel" bson:"defaultLabel"`   // Default label name
	EmailCount    int       `json:"emailCount" bson:"emailCount"`       // Number of emails from this sender
	CreatedAt     time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt" bson:"updatedAt"`

	// ShowRemoteImages is "always show the remote images of this sender",
	// stored under the bare address (api/remote_images.go).
	ShowRemoteImages bool `json:"showRemoteImages,omitempty" bson:"showRemoteImages,omitempty"`
}

// SmartLabel represents an AI-managed label category
type SmartLabel struct {
	ID           string    `json:"id" bson:"_id,omitempty"`
	UserID       string    `json:"userId" bson:"userId"`
	Name         string    `json:"name" bson:"name"`                 // Label name (e.g., "E-commerce")
	GmailLabelID string    `json:"gmailLabelId" bson:"gmailLabelId"` // Corresponding Gmail label ID
	Description  string    `json:"description" bson:"description"`   // What this label represents
	Keywords     []string  `json:"keywords" bson:"keywords"`         // Associated keywords for consistency
	EmailCount   int       `json:"emailCount" bson:"emailCount"`     // Number of emails with this label
	CreatedAt    time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt" bson:"updatedAt"`
}

// AnalysisJob tracks an asynchronous batch-analysis run.
type AnalysisJob struct {
	ID                 string   `json:"id" bson:"_id,omitempty"`
	UserID             string   `json:"userId" bson:"userId"`
	Status             string   `json:"status" bson:"status"` // queued, running, done, error
	Total              int      `json:"total" bson:"total"`
	Processed          int      `json:"processed" bson:"processed"`
	AutoApplied        int      `json:"autoApplied" bson:"autoApplied"`
	SuggestionsCreated int      `json:"suggestionsCreated" bson:"suggestionsCreated"`
	CachedHits         int      `json:"cachedHits" bson:"cachedHits"`
	Error              string   `json:"error,omitempty" bson:"error,omitempty"`
	EmailIDs           []string `json:"-" bson:"emailIds"`
	// Mailbox is the mailbox the ids were chosen on, as the screen names it
	// (api mailboxStamp): the job does not run on another one connected
	// since, whose mails have the same numbers.
	Mailbox   string    `json:"-" bson:"mailbox,omitempty"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" bson:"updatedAt"`
}

// AnalysisCacheEntry memoizes an AI verdict for a (from, subject) fingerprint
// so identical emails are never analyzed twice. Content-based, not user-scoped.
type AnalysisCacheEntry struct {
	ID  string `bson:"_id,omitempty"`
	Key string `bson:"key"`
	// Version is database.AnalysisCacheVersion when the verdict was written:
	// an entry of another version is deleted at boot.
	Version    string    `bson:"version"`
	Action     string    `bson:"action"`
	LabelName  string    `bson:"labelName"`
	Confidence float64   `bson:"confidence"`
	Reasoning  string    `bson:"reasoning"`
	CreatedAt  time.Time `bson:"createdAt"`
}

// ============================================
// AI API Request/Response Types
// ============================================

// AnalyzeEmailsRequest is the request body for POST /api/ai/analyze
type AnalyzeEmailsRequest struct {
	EmailIDs []string `json:"emailIds"` // Gmail message IDs to analyze
}

// EmailActionRequest is the request body for POST /api/emails/action
type EmailActionRequest struct {
	MessageID string `json:"messageId"`
	Action    string `json:"action"` // "archive", "delete", "read", "unread"
}

// AnalyzeSenderRequest is the request body for POST /api/ai/analyze-sender
type AnalyzeSenderRequest struct {
	SenderEmail string `json:"senderEmail"`
}

// ApplySuggestionRequest is the request body for POST /api/ai/apply
type ApplySuggestionRequest struct {
	SuggestionID string `json:"suggestionId"`
}

// ApplyBatchRequest is the request body for POST /api/ai/apply-batch
type ApplyBatchRequest struct {
	SuggestionIDs []string `json:"suggestionIds"`
}

// RejectBatchRequest is the request body for POST /api/ai/reject-batch
type RejectBatchRequest struct {
	SuggestionIDs []string `json:"suggestionIds"`
}

// ApplyBulkRequest is the request body for POST /api/ai/apply-bulk
type ApplyBulkRequest struct {
	SenderEmail string `json:"senderEmail"`
	Action      string `json:"action"`    // Action to apply
	LabelName   string `json:"labelName"` // Label to apply (if action = "label")
}

// UpdateSenderPreferenceRequest is the request body for PUT /api/senders/{id}/preferences
type UpdateSenderPreferenceRequest struct {
	AutoApply     bool   `json:"autoApply"`
	DefaultAction string `json:"defaultAction"`
	DefaultLabel  string `json:"defaultLabel"`
}

// Unsubscribe records a completed or assisted unsubscribe from a mailing-list
// sender, keyed by (userId, senderEmail) so it is idempotent. SentTo and
// SentAt are the address and the time of the last unsubscribe mail Mailsorter
// wrote for this sender (over IMAP, through the mailbox's sending server):
// SentAt is what refuses a second one to that address for 24 hours.
type Unsubscribe struct {
	ID          string    `json:"id" bson:"_id,omitempty"`
	UserID      string    `json:"userId" bson:"userId"`
	SenderEmail string    `json:"senderEmail" bson:"senderEmail"`
	SenderName  string    `json:"senderName" bson:"senderName"`
	Method      string    `json:"method" bson:"method"` // "one-click", "browser", "mailto"
	Status      string    `json:"status" bson:"status"` // "done", "opened"
	CreatedAt   time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt" bson:"updatedAt"`
	SentTo      string    `json:"sentTo,omitempty" bson:"sentTo,omitempty"`
	SentAt      time.Time `json:"sentAt,omitzero" bson:"sentAt,omitempty"`
}

// UnsubscribeRequest is the request body for POST /api/unsubscribe
type UnsubscribeRequest struct {
	MessageID   string `json:"messageId"`
	AlsoArchive bool   `json:"alsoArchive"`
}

// Subscription is an aggregated mailing-list sender that advertises an
// unsubscribe link, returned by GET /api/subscriptions.
type Subscription struct {
	SenderEmail string `json:"senderEmail"`
	// SenderEmailShown is the sender's address as the card shows it
	// (protect.ShownAddress), empty when the From names no sender:
	// SenderEmail stays the key the screen sends back.
	SenderEmailShown string `json:"senderEmailShown"`
	SenderName       string `json:"senderName"`
	// SenderNameIsAddress says SenderName is the sender's address, not a
	// name (protect.LabelOf): the card lays it out so its domain is never cut.
	SenderNameIsAddress bool `json:"senderNameIsAddress,omitempty"`
	// SenderUnreadable says the From names no sender (it does not read, two
	// authors, a group): the card is named "Expéditeur illisible" and offers
	// no action on all of its mail, which the server refuses (422).
	SenderUnreadable bool `json:"senderUnreadable,omitempty"`

	EmailCount      int       `json:"emailCount"`
	LastReceived    time.Time `json:"lastReceived"`
	SampleMessageID string    `json:"sampleMessageId"`
	OneClick        bool      `json:"oneClick"`
	Unsubscribed    bool      `json:"unsubscribed"`
}

// SenderStats represents aggregated info about a sender
type SenderStats struct {
	// SenderEmail is the card's key: the raw From the mails were grouped by,
	// which the screen sends back for a sender-wide action. Never shown.
	SenderEmail string `json:"senderEmail"`
	// SenderEmailShown is what the card shows as the sender's address
	// (protect.ShownAddress), empty when the From names no sender.
	SenderEmailShown string `json:"senderEmailShown"`
	SenderDomain     string `json:"senderDomain"`
	// SenderNameIsAddress says SenderName is the sender's address, not a
	// name (protect.LabelOf): the card lays it out so its domain is never cut.
	SenderNameIsAddress bool              `json:"senderNameIsAddress,omitempty"`
	SenderName          string            `json:"senderName"`
	EmailCount          int               `json:"emailCount"`
	Preference          *SenderPreference `json:"preference,omitempty"`
	// SenderUnreadable says the From names no sender (it does not read, two
	// authors, a group): the card is named "Expéditeur illisible" and offers
	// no action on all of its mail, which the server refuses (422).
	SenderUnreadable bool `json:"senderUnreadable,omitempty"`
}

// ============================================
// Pro waitlist
// ============================================

// WaitlistEntry is one person who asked to be told when Pro opens.
//
// It is deliberately not scoped by userId: the point of a pre-launch waitlist
// is to measure intent from cold traffic, so logged-out visitors sign up with
// just an email. UserID is filled in only when the signup came from an
// authenticated session, so we can tell a curious visitor from an actual user.
type WaitlistEntry struct {
	ID        string    `json:"id" bson:"_id,omitempty"`
	Email     string    `json:"email" bson:"email"`
	UserID    string    `json:"userId,omitempty" bson:"userId,omitempty"`
	Source    string    `json:"source" bson:"source"` // which surface the signup came from
	Plan      string    `json:"plan" bson:"plan"`     // which plan was being asked for
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
}

// WaitlistInput is the request body for POST /api/waitlist.
type WaitlistInput struct {
	Email  string `json:"email"`
	Source string `json:"source"`
}

// AIProviderSettings stores per-user AI provider configuration (BYOK).
// The APIKey is encrypted at rest via the instance's Encryptor.
type AIProviderSettings struct {
	UserID    string    `json:"userId" bson:"userId"`
	Provider  string    `json:"provider" bson:"provider"` // "mistral", "openai", "anthropic", "ollama", "openai-compatible"
	APIKey    string    `json:"-" bson:"apiKey"`          // encrypted, never in JSON responses
	Model     string    `json:"model" bson:"model"`
	BaseURL   string    `json:"baseUrl" bson:"baseUrl"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" bson:"updatedAt"`
}

// PasswordReset is one forgotten-password link (api/password_reset.go). Only
// the SHA-256 of its token is stored; UsedAt is set when it is spent.
type PasswordReset struct {
	ID        string     `json:"id" bson:"_id,omitempty"`
	UserID    string     `json:"userId" bson:"userId"`
	TokenHash string     `json:"-" bson:"tokenHash"`
	ExpiresAt time.Time  `json:"expiresAt" bson:"expiresAt"`
	UsedAt    *time.Time `json:"usedAt,omitempty" bson:"usedAt,omitempty"`
	CreatedAt time.Time  `json:"createdAt" bson:"createdAt"`
	// PurgeAt is when the row goes (TTL): an hour after it was made, used or
	// not, so the hourly cap on reset mails counts what it says.
	PurgeAt time.Time `json:"-" bson:"purgeAt"`
}

// ForgotPasswordRequest asks for a reset link.
type ForgotPasswordRequest struct {
	Email string `json:"email"`
}

// ResetPasswordRequest sets a new password from a link.
type ResetPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}
