// Package types holds the API response structures and domain models that
// the Zenfra CLI uses.
package types

import (
	"encoding/json"
	"time"
)

// Organization is the answer of GET /organizations/current, complete,
// because -o json/yaml print it.
type Organization struct {
	ID        string               `json:"id"`
	Name      string               `json:"name"`
	Slug      string               `json:"slug"`
	Settings  OrganizationSettings `json:"settings"`
	Billing   *OrganizationBilling `json:"billing,omitempty"`
	CreatedAt time.Time            `json:"created_at"`
	UpdatedAt time.Time            `json:"updated_at,omitzero"`
	Seats     *OrganizationSeats   `json:"seats,omitempty"`
}

// OrganizationSettings is the settings object of an organization.
type OrganizationSettings struct {
	DefaultIACTool     IACTool        `json:"default_iac_tool"`
	RunTimeoutMinutes  int            `json:"run_timeout_minutes"`
	PlanTimeoutMinutes int            `json:"plan_timeout_minutes"`
	AuditRetentionDays int            `json:"audit_retention_days"`
	ApprovalPolicy     ApprovalPolicy `json:"approval_policy"`
	RequireSSO         bool           `json:"require_sso"`
	RunObservability   bool           `json:"run_observability"`
}

// IACTool is an IaC engine and version.
type IACTool struct {
	Engine  string `json:"engine"`
	Version string `json:"version"`
}

// ApprovalPolicy is the run approval policy of an organization.
type ApprovalPolicy struct {
	RequiredApprovals int  `json:"required_approvals"`
	BlockSelfApproval bool `json:"block_self_approval"`
}

// OrganizationBilling is the billing object of an organization.
type OrganizationBilling struct {
	Plan            string          `json:"plan"`
	SlotLimit       int             `json:"slot_limit"`
	SlotsUsed       int             `json:"slots_used"`
	SlotsAvailable  int             `json:"slots_available"`
	EnforcementMode string          `json:"enforcement_mode"`
	FeatureFlags    map[string]bool `json:"feature_flags"`
}

// OrganizationSeats is the seats object of an organization; Max is null
// without a seat limit.
type OrganizationSeats struct {
	Used int  `json:"used"`
	Max  *int `json:"max"`
}

// User is the answer of GET /users/me.
type User struct {
	ID             string            `json:"id"`
	Email          string            `json:"email"`
	Name           string            `json:"name"`
	OrganizationID string            `json:"organization_id"`
	Role           string            `json:"role"`
	EmailVerified  bool              `json:"email_verified"`
	Organization   *UserOrganization `json:"organization,omitempty"`
	raw            json.RawMessage   // the API object, for -o json/yaml
}

// UserOrganization is the organization object of GET /users/me; the server
// sends it best effort.
type UserOrganization struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	Plan string `json:"plan"`
}

// Space is a space as the API returns it, with allowed_actions.
type Space struct {
	ID             string          `json:"id"`
	OrganizationID string          `json:"organization_id"`
	Name           string          `json:"name"`
	Slug           string          `json:"slug"`
	Description    string          `json:"description,omitempty"`
	ParentID       string          `json:"parent_id,omitempty"`
	StackCount     int             `json:"stack_count"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
	raw            json.RawMessage // the API object, for -o json/yaml
}

// Stack is a stack as the API returns it, with last_run and more.
type Stack struct {
	ID              string      `json:"id"`
	OrganizationID  string      `json:"organization_id"`
	SpaceID         string      `json:"space_id"`
	Name            string      `json:"name"`
	Slug            string      `json:"slug"`
	WorkerPoolID    string      `json:"worker_pool_id,omitempty"`
	WorkerPoolName  string      `json:"worker_pool_name,omitempty"`
	AllowPublicPool bool        `json:"allow_public_pool"`
	IAC             IACTool     `json:"iac"`
	Source          StackSource `json:"source"`
	// StateManagement is nil when the API sent no block; read it with StateMode.
	StateManagement *StackStateManagement `json:"state_management,omitempty"`
	CreatedAt       time.Time             `json:"created_at"`
	UpdatedAt       time.Time             `json:"updated_at"`
	raw             json.RawMessage       // the API object, for -o json/yaml
}

// StackStateManagement says who owns the Terraform state of a stack:
// "managed" (Zenfra) or "external" (the stack's own backend block).
type StackStateManagement struct {
	Mode string `json:"mode"`
}

// StateMode is the state mode of the stack. No block is the legacy answer
// and means "managed"; a present block gives its mode as it is, so an empty
// or unknown mode never reads as "managed".
func (s *Stack) StateMode() string {
	if s.StateManagement == nil {
		return "managed"
	}
	return s.StateManagement.Mode
}

// StackSourceUpdate is the answer of PUT /stacks/{id}/source: the source and
// the triggers after the write. It has no stack ID or name.
type StackSourceUpdate struct {
	Source   StackSource     `json:"source"`
	Triggers StackTriggers   `json:"triggers"`
	raw      json.RawMessage // the API object, for -o json/yaml
}

// StackTriggers are the events that start runs of a stack.
type StackTriggers struct {
	OnPush struct {
		Enabled bool     `json:"enabled"`
		Paths   []string `json:"paths,omitempty"`
	} `json:"on_push"`
	OnPullRequest struct {
		Enabled bool `json:"enabled"`
	} `json:"on_pull_request"`
}

// StackSource is the source of a stack: type raw_git or vcs, with that arm set.
type StackSource struct {
	Type   string             `json:"type"`
	RawGit *StackSourceRawGit `json:"raw_git,omitempty"`
	VCS    *StackSourceVCS    `json:"vcs,omitempty"`
}

// StackSourceRawGit is a raw git source: a repository URL and a ref.
type StackSourceRawGit struct {
	URL  string         `json:"url"`
	Ref  StackSourceRef `json:"ref"`
	Path string         `json:"path,omitempty"`
}

// StackSourceVCS is a source through a VCS integration: a repository of
// that integration and a ref. The server checks that they match.
type StackSourceVCS struct {
	Provider      string         `json:"provider"`
	IntegrationID string         `json:"integration_id"`
	RepositoryID  string         `json:"repository_id"`
	Ref           StackSourceRef `json:"ref"`
	Path          string         `json:"path,omitempty"`
}

// StackSourceRef is the ref of a source; type is "branch".
type StackSourceRef struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

// Bundle is a bundle as the API returns it.
type Bundle struct {
	ID                  string          `json:"id"`
	OrganizationID      string          `json:"organization_id"`
	SpaceID             string          `json:"space_id"`
	Name                string          `json:"name"`
	Slug                string          `json:"slug"`
	Description         string          `json:"description"`
	Labels              []string        `json:"labels"`
	AttachedStacksCount int64           `json:"attached_stacks_count"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
	raw                 json.RawMessage // the API object, for -o json/yaml
}

// Run is the answer of GET /runs/{id}.
type Run struct {
	ID          string          `json:"id"`
	StackID     string          `json:"stack_id"`
	Type        string          `json:"type"`
	Status      string          `json:"status"`
	TriggeredBy string          `json:"triggered_by"`
	TriggeredAt time.Time       `json:"triggered_at"`
	GitRef      string          `json:"git_ref,omitempty"`
	raw         json.RawMessage // the API object, for -o json/yaml
}

// StackBundle is one item of GET /stacks/{id}/bundles. Source is
// "explicit" (a stored attachment) or "auto" (a label match: no id, priority
// or attached_at).
type StackBundle struct {
	ID         string     `json:"id,omitempty"`
	BundleID   string     `json:"bundle_id"`
	BundleSlug string     `json:"bundle_slug,omitempty"`
	Source     string     `json:"source"`
	Priority   *int       `json:"priority,omitempty"`
	AttachedAt *time.Time `json:"attached_at,omitempty"`

	raw json.RawMessage // the API object, for -o json/yaml
}

// WorkerPool is a worker pool as the API returns it.
type WorkerPool struct {
	ID                 string          `json:"id"`
	OrganizationID     string          `json:"organization_id"`
	Name               string          `json:"name"`
	PoolType           string          `json:"pool_type"`
	Active             bool            `json:"active"`
	ActiveWorkersCount int64           `json:"active_workers_count"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
	raw                json.RawMessage // the API object, for -o json/yaml
}

// VCSRepository is one repository of a VCS integration, as GET
// /vcs/integrations/{id}/repos returns it. Its ID is what a vcs source needs.
type VCSRepository struct {
	ID            string          `json:"id"`
	IntegrationID string          `json:"integration_id"`
	Provider      string          `json:"provider"`
	ProviderRepo  VCSProviderRepo `json:"provider_repo"`
	Enabled       bool            `json:"enabled"`
	raw           json.RawMessage // the API object, for -o json/yaml
}

// VCSProviderRepo is the repository as the provider names it.
type VCSProviderRepo struct {
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
}

// CloudIntegration is a cloud integration as GET /cloud/integrations returns it.
// CreatedAt stays a string: no command reads it.
type CloudIntegration struct {
	ID             string               `json:"id"`
	OrganizationID string               `json:"organization_id"`
	SpaceID        string               `json:"space_id"`
	Name           string               `json:"name"`
	Provider       string               `json:"provider"`
	Status         string               `json:"status"`
	AWS            *CloudIntegrationAWS `json:"aws,omitempty"`
	CreatedAt      string               `json:"created_at"`
	raw            json.RawMessage      // the API object, for -o json/yaml
}

// CloudIntegrationAWS is the AWS part of a cloud integration.
type CloudIntegrationAWS struct {
	RoleARN string `json:"role_arn"`
}

// CloudAttachment is one attachment of a cloud integration to a stack, as the
// attach answer and GET /cloud/integrations/{id}/attachments give it. Read and
// Write are nil when the API leaves them out, so an absent field is never
// taken as false. Permission is only the highest grant: it cannot tell a
// write-only attachment from a read and write one. CreatedAt stays a string:
// no command reads it, and an odd format must not fail an attach that worked.
type CloudAttachment struct {
	ID            string            `json:"id"`
	IntegrationID string            `json:"integration_id"`
	StackID       string            `json:"stack_id"`
	Read          *bool             `json:"read"`
	Write         *bool             `json:"write"`
	Permission    string            `json:"permission"`
	ExternalIDs   map[string]string `json:"external_ids"`
	CreatedAt     string            `json:"created_at"`
	raw           json.RawMessage   // the API object, for -o json/yaml
}

// Request types for CRUD operations

// AttachCloudIntegrationRequest is the body of POST
// /cloud/integrations/{id}/attachments. Both booleans are always sent: the
// API's default (neither set means both) never decides.
type AttachCloudIntegrationRequest struct {
	StackID string `json:"stack_id"`
	Read    bool   `json:"read"`
	Write   bool   `json:"write"`
}

// CreateSpaceRequest is the body of POST /spaces without inherit_bundles.
// The API refuses a space without a parent.
type CreateSpaceRequest struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description,omitempty"`
	ParentID    string `json:"parent_id"`
}

// UpdateSpaceRequest is the body of PUT /spaces/{id}: a nil field is left
// unchanged, a pointer to "" clears it.
type UpdateSpaceRequest struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
}

// CreateStackRequest is the body of POST /stacks for a raw git source.
// allow_public_pool is never sent: the server default is false.
type CreateStackRequest struct {
	SpaceID      string      `json:"space_id"`
	Name         string      `json:"name"`
	Slug         string      `json:"slug,omitempty"`
	WorkerPoolID string      `json:"worker_pool_id,omitempty"`
	IAC          IACTool     `json:"iac"`
	Source       StackSource `json:"source"`
	// StateManagement is always sent, so the API default never decides the mode.
	StateManagement StackStateManagement `json:"state_management"`
}

// UpdateStackRequest is the body of PUT /stacks/{id}; a nil field is left
// unchanged. The server ignores worker_pool_id on a stack that uses the
// public pool unless allow_public_pool is false in the same request.
type UpdateStackRequest struct {
	Name            *string      `json:"name,omitempty"`
	WorkerPoolID    *string      `json:"worker_pool_id,omitempty"`
	AllowPublicPool *bool        `json:"allow_public_pool,omitempty"`
	Source          *StackSource `json:"source,omitempty"` // replaces the whole source
}

// CreateBundleRequest is the body of POST /bundles without labels, space_id
// and auto_attach_labels.
type CreateBundleRequest struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
}

// UpdateBundleRequest is the body of PUT /bundles/{id}; the CLI changes only
// the description.
type UpdateBundleRequest struct {
	Description *string `json:"description,omitempty"`
}

// Acknowledgment is an API answer that holds only a message, such as
// PUT /bundles/{id}.
type Acknowledgment struct {
	Message string `json:"message"`
}

// CreateWorkerPoolRequest is the body of POST /worker-pools.
type CreateWorkerPoolRequest struct {
	Name string `json:"name"`
}

// WorkerPoolCreated is the answer of POST /worker-pools. The API
// returns the pool's worker key only in this answer.
type WorkerPoolCreated struct {
	Pool   WorkerPool `json:"pool"`
	APIKey string     `json:"api_key"`
}

// UpdateWorkerPoolRequest is the body of PATCH /worker-pools/{id}; a nil
// field is left unchanged.
type UpdateWorkerPoolRequest struct {
	Name   *string `json:"name,omitempty"`
	Active *bool   `json:"active,omitempty"`
}

// CreateRunRequest is the body of POST /runs.
type CreateRunRequest struct {
	Type             string            `json:"type"`
	StackID          string            `json:"stack_id"`
	RuntimeVariables map[string]string `json:"runtime_variables,omitempty"`
}

// RunCreated is the answer of POST /runs.
type RunCreated struct {
	RunID            string `json:"run_id"`
	Status           string `json:"status"`
	Type             string `json:"type"`
	RequiresApproval bool   `json:"requires_approval"`
}

// RunApproval is the answer of POST /runs/{id}/approve. A partial quorum keeps
// the run AWAITING_APPROVAL with approved_by and approved_at empty.
type RunApproval struct {
	RunID             string `json:"run_id"`
	Status            string `json:"status"`
	ApprovedBy        string `json:"approved_by"`
	ApprovedAt        string `json:"approved_at"`
	RequiresApproval  bool   `json:"requires_approval"`
	ApprovalsCounted  int    `json:"approvals_counted"`
	RequiredApprovals int    `json:"required_approvals"`
	Transitioned      bool   `json:"transitioned"`
}

// RunCancel is the answer of POST /runs/{id}/cancel. Action is
// cancel_requested, cancelled_immediately, already_cancelled or already_terminal.
type RunCancel struct {
	RunID         string  `json:"run_id"`
	Status        string  `json:"status"`
	CancelledBy   string  `json:"cancelled_by"`
	CancelledAt   string  `json:"cancelled_at"`
	Action        string  `json:"action"`
	GraceDeadline *string `json:"grace_deadline,omitempty"`
}

// AttachBundleRequest is the body of POST /stacks/{id}/bundles.
type AttachBundleRequest struct {
	BundleID string `json:"bundle_id"`
}

type DetachBundleRequest struct {
	BundleID string `json:"bundle_id"`
}
