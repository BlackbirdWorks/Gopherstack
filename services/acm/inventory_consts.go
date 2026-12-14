package acm

const (
	sevCritical      = "CRITICAL"
	sevHigh          = "HIGH"
	sevMedium        = "MEDIUM"
	sevLow           = "LOW"
	sevInformational = "INFORMATIONAL"

	aggHighestSeverity = "HIGHEST_FINDING_SEVERITY"
	aggExpiryWindow    = "EXPIRY_WINDOW"
	aggStatusComplete  = "COMPLETE"
	countExact         = "EXACT"
	materialX509       = "X509_CERTIFICATE"
	usageInUse         = "IN_USE"

	predAcmCertificateArn = "AcmCertificateArn"
	predDomain            = "Domain"
	predPcaAuthorityArn   = "PcaCertificateAuthorityArn"
	predNotAfter          = "NotAfter"

	filterKindNot  = "not"
	filterKindPred = "pred"

	matchAny        = "ANY"
	matchContains   = "CONTAINS"
	orderAscending  = "ASCENDING"
	sortNotBefore   = "NOT_BEFORE"
	sortKeyAlgoName = "KEY_ALGORITHM"
)
