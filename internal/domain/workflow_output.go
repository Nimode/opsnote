package domain

import "time"

const CollectionNameWorkflowOutput = "workflow_output"

type WorkflowOutput struct {
	Meta
	WorkflowId string                 `db:"workflowRef" json:"workflowId"`
	RunId      string                 `db:"runRef"      json:"runId"`
	NodeId     string                 `db:"nodeId"      json:"nodeId"`
	NodeConfig WorkflowNodeConfig     `db:"nodeConfig"  json:"nodeConfig"`
	Outputs    []*WorkflowOutputEntry `db:"outputs"     json:"outputs"`
	Succeeded  bool                   `db:"succeeded"   json:"succeeded"`
}

type WorkflowOutputEntry struct {
	Type                string               `json:"type"`
	Name                string               `json:"name"`
	Value               string               `json:"value"`
	ValueType           string               `json:"valueType"`
	CertificateSnapshot *CertificateSnapshot `json:"certificateSnapshot,omitempty"`
}

type CertificateSnapshot struct {
	Certificate       string    `json:"certificate"`
	SerialNumber      string    `json:"serialNumber"`
	SubjectName       string    `json:"subjectName"`
	SubjectAltNames   string    `json:"subjectAltNames"`
	IssuerName        string    `json:"issuerName"`
	IssuerOrg         string    `json:"issuerOrg"`
	KeyAlgorithm      string    `json:"keyAlgorithm"`
	ValidityNotBefore time.Time `json:"validityNotBefore"`
	ValidityNotAfter  time.Time `json:"validityNotAfter"`
	IsRevoked         bool      `json:"isRevoked"`
}
