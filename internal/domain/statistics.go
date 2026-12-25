package domain

type Statistics struct {
	DomainTotal             int `json:"domainTotal"`
	DomainExpired           int `json:"domainExpired"`
	DomainExpiringSoon      int `json:"domainExpiringSoon"`
	DomainUnknown           int `json:"domainUnknown"`
	ServerTotal             int `json:"serverTotal"`
	ServerExpired           int `json:"serverExpired"`
	ServerExpiringSoon      int `json:"serverExpiringSoon"`
	ServerUnknown           int `json:"serverUnknown"`
	CertificateTotal        int `json:"certificateTotal"`
	CertificateExpiringSoon int `json:"certificateExpiringSoon"`
	CertificateExpired      int `json:"certificateExpired"`

	WorkflowTotal           int               `json:"workflowTotal"`
	WorkflowEnabled         int               `json:"workflowEnabled"`
	WorkflowDisabled        int               `json:"workflowDisabled"`
	WorkflowScheduled       int               `json:"workflowScheduled"`
	Runs24h                 int               `json:"runs24h"`
	Succeeded24h            int               `json:"succeeded24h"`
	Failed24h               int               `json:"failed24h"`
	Canceled24h             int               `json:"canceled24h"`
	Running                 int               `json:"running"`
	Pending                 int               `json:"pending"`
	AssetsWarningDays       int               `json:"assetsWarningDays"`
	CertificatesWarningDays int               `json:"certificatesWarningDays"`
	UpdatedAt               string            `json:"updatedAt"`
	ExpiryItems             []DashboardExpiry `json:"expiryItems"`
	RecentRuns              []DashboardRun    `json:"recentRuns"`
	FailedRuns              []DashboardRun    `json:"failedRuns"`
}

type DashboardExpiry struct {
	ID        string `json:"id" db:"id"`
	Kind      string `json:"kind" db:"kind"`
	Name      string `json:"name" db:"name"`
	ExpiresAt string `json:"expiresAt" db:"expiresAt"`
}
type DashboardRun struct {
	ID         string `json:"id" db:"id"`
	WorkflowID string `json:"workflowId" db:"workflowId"`
	Name       string `json:"name" db:"name"`
	Status     string `json:"status" db:"status"`
	StartedAt  string `json:"startedAt" db:"startedAt"`
	EndedAt    string `json:"endedAt" db:"endedAt"`
}
