package redshift

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	expressWorkgroupName     = "express-default"
	expressDBName            = "dev"
	expressPort              = 5439
	expressMinCapacity       = 64
	expressMaxCapacity       = 1024
	expressCapacityStep      = 8
	expressUnset             = "-1"
	maxPrincipalsPerRoleType = 10
	maxS3TableNames          = 256
	maxS3TableNameLen        = 128
	logDestCloudwatch        = "cloudwatch"
	logDestS3Table           = "s3table"
	s3TableEnable            = "Enable"
	s3TableDisable           = "Disable"
	s3TableAll               = "all"
	granularityWorkgroup     = "workgroup"
	granularityAccount       = "account"
	maxQueryExecutionTime    = "max_query_execution_time"
	roleKindRole             = "role"
	roleKindUser             = "user"
)

const (
	paramUserActivityLogging = "enable_user_activity_logging"
	paramQueryGroup          = "query_group"
	paramSearchPath          = "search_path"
	ruleMaxBlocksRead        = 1_048_575
	ruleMaxSkew              = 99
	ruleMaxRows              = 999_999_999_999_999
	ruleMaxSeconds           = 86_399
	ruleMaxTempBlocks        = 319_815_679
	arnFieldCount            = 6
	resolvedIDLen            = 17
)

//nolint:gochecknoglobals // static lookup tables, never mutated
var (
	expressRoleTypes = []string{"sys:dba", "sys:monitor", "sys:operator", "sys:secadmin", "sys:superuser"}
	expressLogExport = []string{"connectionlog", "useractivitylog", "userlog"}

	expressBoolParams = map[string]bool{
		"enable_case_sensitive_identifier": true, "enable_large_strings_opt_in": true,
		paramUserActivityLogging: true, "use_fips_ssl": true,
	}
	expressStringParams = map[string]bool{"datestyle": true, paramQueryGroup: true, paramSearchPath: true}
	expressRuleMax      = map[string]int64{
		"max_io_skew": ruleMaxSkew, "max_join_row_count": ruleMaxRows,
		"max_nested_loop_join_row_count": ruleMaxRows, "max_query_blocks_read": ruleMaxBlocksRead,
		maxQueryExecutionTime: ruleMaxSeconds, "max_query_queue_time": ruleMaxSeconds,
		"max_query_temp_blocks_to_disk": ruleMaxTempBlocks, "max_return_row_count": ruleMaxRows,
		"max_scan_row_count": ruleMaxRows,
	}
	expressDefaultParams = [][2]string{
		{"datestyle", "ISO, MDY"}, {"enable_case_sensitive_identifier", valFalse},
		{"enable_large_strings_opt_in", valFalse}, {paramUserActivityLogging, "true"},
		{paramQueryGroup, "default"}, {paramSearchPath, "$user, public"}, {"use_fips_ssl", valFalse},
	}
)

// ExpressConfig is the singleton configuration of Redshift Serverless with express configuration.
type ExpressConfig struct {
	Key                string            `json:"key"`
	Params             map[string]string `json:"params,omitempty"`
	LogExports         []string          `json:"logExports"`
	S3TableGranularity string            `json:"s3TableGranularity,omitempty"`
	S3TableKmsKeyID    string            `json:"s3TableKmsKeyId,omitempty"`
	S3Tables           []string          `json:"s3Tables,omitempty"`
	MaxCapacity        int32             `json:"maxCapacity,omitempty"`
	S3TablesEnabled    bool              `json:"s3TablesEnabled,omitempty"`
	S3TablesAll        bool              `json:"s3TablesAll,omitempty"`
}

// RoleAssociation links an IAM principal to a system-defined role.
type RoleAssociation struct {
	RoleType         string `json:"roleType"`
	PrincipalArn     string `json:"principalArn"`
	ResolvedUniqueID string `json:"resolvedUniqueId"`
}

// ExpressParam is one configuration parameter.
type ExpressParam struct {
	Key   string
	Value string
}

// ExpressLoggingUpdate is the LoggingConfiguration of UpdateExpressConfiguration.
type ExpressLoggingUpdate struct {
	LogDestinationType string
	S3TableAction      string
	S3TableGranularity string
	S3TableKmsKeyID    string
	LogExports         []string
	S3TableNames       []string
	HasLogExports      bool
}

// ExpressUpdate is an UpdateExpressConfiguration request.
type ExpressUpdate struct {
	MaxCapacity *int32
	Logging     *ExpressLoggingUpdate
	Params      []ExpressParam
	HasParams   bool
}

// ExpressView is the response view of the express configuration.
type ExpressView struct {
	WorkgroupArn       string
	Params             []ExpressParam
	LogExports         []string
	S3TableGranularity string
	S3Tables           []string
	MaxCapacity        int32
	S3Published        bool
	S3TablesAll        bool
}

// RoleAssociationGroup is the principals associated with one role type.
type RoleAssociationGroup struct {
	RoleType   string
	Principals []RoleAssociation
}

func expressConfigKeyFn(v *ExpressConfig) string { return v.Key }

func roleAssociationKeyFn(v *RoleAssociation) string { return v.RoleType + "|" + v.PrincipalArn }

func (b *InMemoryBackend) expressTargetArn() string {
	return arn.Build("redshift-serverless", b.region, b.accountID, "workgroup/express/"+expressWorkgroupName)
}

// ExpressEndpointAddress is the express-default regional endpoint host.
func (b *InMemoryBackend) ExpressEndpointAddress() string {
	return expressWorkgroupName + ".express." + b.region + ".redshift-serverless.amazonaws.com"
}

// expressLocked activates express configuration on first use and returns a copy.
func (b *InMemoryBackend) expressLocked() *ExpressConfig {
	if c, ok := b.slExpressConfig.Get(expressWorkgroupName); ok {
		return c
	}

	c := &ExpressConfig{Key: expressWorkgroupName, LogExports: slices.Clone(expressLogExport)}
	b.slExpressConfig.Put(c)

	return c
}

func (b *InMemoryBackend) expressViewLocked(c *ExpressConfig) ExpressView {
	v := ExpressView{
		WorkgroupArn:       b.expressTargetArn(),
		LogExports:         slices.Clone(c.LogExports),
		S3TableGranularity: c.S3TableGranularity,
		S3Tables:           slices.Clone(c.S3Tables),
		MaxCapacity:        c.MaxCapacity,
		S3Published:        c.S3TablesEnabled,
		S3TablesAll:        c.S3TablesAll,
	}

	for _, d := range expressDefaultParams {
		val := d[1]
		if set, ok := c.Params[d[0]]; ok {
			val = set
		}

		v.Params = append(v.Params, ExpressParam{Key: d[0], Value: val})
	}

	if _, removed := c.Params[maxQueryExecutionTime]; !removed {
		v.Params = append(v.Params, ExpressParam{Key: maxQueryExecutionTime, Value: "14400"})
	}

	for _, k := range slices.Sorted(maps.Keys(c.Params)) {
		if _, isDefault := expressDefaultValue(k); isDefault || c.Params[k] == expressUnset {
			continue
		}

		v.Params = append(v.Params, ExpressParam{Key: k, Value: c.Params[k]})
	}

	return v
}

func expressDefaultValue(key string) (string, bool) {
	for _, d := range expressDefaultParams {
		if d[0] == key {
			return d[1], true
		}
	}

	return "", false
}

// GetExpressConfiguration returns the express configuration, activating it on first call.
func (b *InMemoryBackend) GetExpressConfiguration() ExpressView {
	b.mu.Lock("GetExpressConfiguration")
	defer b.mu.Unlock()

	return b.expressViewLocked(b.expressLocked())
}

func validateExpressParam(p ExpressParam) error {
	switch {
	case expressBoolParams[p.Key]:
		if p.Value != "true" && p.Value != valFalse {
			return fmt.Errorf("%w: %s must be true or false", ErrServerlessValidation, p.Key)
		}
	case expressStringParams[p.Key]:
		if p.Value == "" {
			return fmt.Errorf("%w: %s must not be empty", ErrServerlessValidation, p.Key)
		}
	case expressRuleMax[p.Key] > 0:
		n, err := strconv.ParseInt(p.Value, 10, 64)
		if err != nil || n < -1 || n > expressRuleMax[p.Key] {
			return fmt.Errorf(
				"%w: %s must be -1 or between 0 and %d",
				ErrServerlessValidation,
				p.Key,
				expressRuleMax[p.Key],
			)
		}
	default:
		return fmt.Errorf(
			"%w: parameter %q is not supported on the express configuration",
			ErrServerlessValidation,
			p.Key,
		)
	}

	return nil
}

func validateExpressUpdate(u *ExpressUpdate) error {
	set := 0

	for _, present := range []bool{u.HasParams, u.MaxCapacity != nil, u.Logging != nil} {
		if present {
			set++
		}
	}

	if set != 1 {
		return fmt.Errorf(
			"%w: specify exactly one of configParameters, maxCapacity, or loggingConfiguration",
			ErrServerlessValidation,
		)
	}

	for _, p := range u.Params {
		if err := validateExpressParam(p); err != nil {
			return err
		}
	}

	if mc := u.MaxCapacity; mc != nil && *mc != -1 &&
		(*mc < expressMinCapacity || *mc > expressMaxCapacity || *mc%expressCapacityStep != 0) {
		return fmt.Errorf("%w: maxCapacity must be -1 or 64-1024 in multiples of 8", ErrServerlessValidation)
	}

	if u.Logging != nil {
		return validateExpressLogging(u.Logging)
	}

	return nil
}

func validateExpressLogging(l *ExpressLoggingUpdate) error {
	switch l.LogDestinationType {
	case "", logDestCloudwatch:
		if !l.HasLogExports {
			return fmt.Errorf("%w: logExports is required for cloudwatch logging", ErrServerlessValidation)
		}

		if l.S3TableAction != "" || l.S3TableGranularity != "" || l.S3TableKmsKeyID != "" || len(l.S3TableNames) > 0 {
			return fmt.Errorf("%w: s3table settings need logDestinationType s3table", ErrServerlessValidation)
		}

		for _, e := range l.LogExports {
			if !slices.Contains(expressLogExport, e) {
				return fmt.Errorf("%w: logExports value %q is not valid", ErrServerlessValidation, e)
			}
		}
	case logDestS3Table:
		return validateS3TableLogging(l)
	default:
		return fmt.Errorf("%w: logDestinationType %q is not valid", ErrServerlessValidation, l.LogDestinationType)
	}

	return nil
}

func validateS3TableLogging(l *ExpressLoggingUpdate) error {
	if l.HasLogExports {
		return fmt.Errorf("%w: logExports can't be specified with s3table", ErrServerlessValidation)
	}

	if l.S3TableAction != "" && l.S3TableAction != s3TableEnable && l.S3TableAction != s3TableDisable {
		return fmt.Errorf("%w: s3TableAction must be Enable or Disable", ErrServerlessValidation)
	}

	if g := l.S3TableGranularity; g != "" && g != granularityWorkgroup && g != granularityAccount {
		return fmt.Errorf("%w: s3TableGranularity must be workgroup or account", ErrServerlessValidation)
	}

	if len(l.S3TableNames) > maxS3TableNames {
		return fmt.Errorf("%w: s3TableNames can have at most %d names", ErrServerlessValidation, maxS3TableNames)
	}

	for _, n := range l.S3TableNames {
		if n == "" || len(n) > maxS3TableNameLen || n != s3TableAll && !strings.HasPrefix(n, "sys_") {
			return fmt.Errorf("%w: s3TableNames value %q must be sys_* or all", ErrServerlessValidation, n)
		}
	}

	return nil
}

// UpdateExpressConfiguration applies exactly one of parameters, capacity or logging changes.
func (b *InMemoryBackend) UpdateExpressConfiguration(u ExpressUpdate) (ExpressView, error) {
	if err := validateExpressUpdate(&u); err != nil {
		return ExpressView{}, err
	}

	b.mu.Lock("UpdateExpressConfiguration")
	defer b.mu.Unlock()

	cur := *b.expressLocked()
	cur.Params = cloneStringMap(cur.Params)
	cur.LogExports = slices.Clone(cur.LogExports)
	cur.S3Tables = slices.Clone(cur.S3Tables)

	switch {
	case u.HasParams:
		applyExpressParams(&cur, u.Params)
	case u.MaxCapacity != nil:
		cur.MaxCapacity = max(*u.MaxCapacity, 0)
	default:
		applyExpressLogging(&cur, u.Logging)
	}

	b.slExpressConfig.Put(&cur)

	return b.expressViewLocked(&cur), nil
}

func cloneStringMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}

	return maps.Clone(m)
}

func applyExpressParams(c *ExpressConfig, params []ExpressParam) {
	for _, p := range params {
		removeRule := p.Value == expressUnset && expressRuleMax[p.Key] > 0

		switch {
		case removeRule && p.Key == maxQueryExecutionTime:
			c.Params[p.Key] = expressUnset
		case removeRule:
			delete(c.Params, p.Key)
		default:
			c.Params[p.Key] = p.Value
		}
	}
}

func applyExpressLogging(c *ExpressConfig, l *ExpressLoggingUpdate) {
	if l.LogDestinationType != logDestS3Table {
		c.LogExports = slices.Sorted(slices.Values(slices.Compact(slices.Sorted(slices.Values(l.LogExports)))))

		return
	}

	names := slices.Compact(slices.Sorted(slices.Values(l.S3TableNames)))
	all := len(names) == 0 || slices.Contains(names, s3TableAll)

	if l.S3TableAction == s3TableDisable {
		if all {
			c.S3TablesEnabled, c.S3TablesAll, c.S3Tables = false, false, nil
		} else {
			c.S3Tables = slices.DeleteFunc(c.S3Tables, func(n string) bool { return slices.Contains(names, n) })
			c.S3TablesEnabled = c.S3TablesAll || len(c.S3Tables) > 0
		}

		return
	}

	c.S3TablesEnabled = true
	c.S3TableGranularity = cmpOr(l.S3TableGranularity, cmpOr(c.S3TableGranularity, granularityWorkgroup))
	c.S3TableKmsKeyID = l.S3TableKmsKeyID

	if all {
		c.S3TablesAll, c.S3Tables = true, nil

		return
	}

	c.S3Tables = slices.Compact(slices.Sorted(slices.Values(append(c.S3Tables, names...))))
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}

	return b
}

func (b *InMemoryBackend) validateExpressTarget(targetArn string) error {
	if targetArn != b.expressTargetArn() {
		return fmt.Errorf("%w: targetArn must be %s", ErrServerlessValidation, b.expressTargetArn())
	}

	return nil
}

func validateRoleType(roleType string) error {
	if !slices.Contains(expressRoleTypes, roleType) {
		return fmt.Errorf("%w: roleType %q is not a system-defined role", ErrServerlessValidation, roleType)
	}

	return nil
}

func (b *InMemoryBackend) principalKind(principalArn string) (string, error) {
	if arn.HasService(principalArn, "iam") {
		parts := strings.SplitN(principalArn, ":", arnFieldCount)
		if len(parts) == arnFieldCount && parts[4] == b.accountID {
			switch {
			case strings.HasPrefix(parts[5], "role/"):
				return roleKindRole, nil
			case strings.HasPrefix(parts[5], "user/"):
				return roleKindUser, nil
			}
		}
	}

	return "", fmt.Errorf("%w: principal must be an IAM role or user ARN in this account", ErrServerlessValidation)
}

// CreateRoleAssociation associates an IAM principal with a system-defined role; repeating it is a no-op.
func (b *InMemoryBackend) CreateRoleAssociation(targetArn, roleType, principalArn string) (*RoleAssociation, error) {
	if err := b.validateExpressTarget(targetArn); err != nil {
		return nil, err
	}

	if err := validateRoleType(roleType); err != nil {
		return nil, err
	}

	kind, err := b.principalKind(principalArn)
	if err != nil {
		return nil, err
	}

	b.mu.Lock("CreateRoleAssociation")
	defer b.mu.Unlock()

	b.expressLocked()

	key := roleType + "|" + principalArn
	if existing, ok := b.slRoleAssociations.Get(key); ok {
		cp := *existing

		return &cp, nil
	}

	count := 0

	for _, a := range b.slRoleAssociations.All() {
		if a.RoleType == roleType {
			count++
		}
	}

	if count >= maxPrincipalsPerRoleType {
		return nil, fmt.Errorf(
			"%w: %s already has %d principals",
			ErrServerlessQuota,
			roleType,
			maxPrincipalsPerRoleType,
		)
	}

	prefix := "AROA"
	if kind == roleKindUser {
		prefix = "AIDA"
	}

	assoc := &RoleAssociation{
		RoleType:         roleType,
		PrincipalArn:     principalArn,
		ResolvedUniqueID: strings.ToUpper(awsid.NewN(prefix, resolvedIDLen)),
	}
	b.slRoleAssociations.Put(assoc)

	cp := *assoc

	return &cp, nil
}

// DeleteRoleAssociation removes an association and returns it, or nil when none existed.
func (b *InMemoryBackend) DeleteRoleAssociation(targetArn, roleType, principalArn string) (*RoleAssociation, error) {
	if err := b.validateExpressTarget(targetArn); err != nil {
		return nil, err
	}

	if err := validateRoleType(roleType); err != nil {
		return nil, err
	}

	b.mu.Lock("DeleteRoleAssociation")
	defer b.mu.Unlock()

	b.expressLocked()

	key := roleType + "|" + principalArn

	existing, ok := b.slRoleAssociations.Get(key)
	if !ok {
		return nil, nil //nolint:nilnil // nil association means none existed
	}

	cp := *existing
	b.slRoleAssociations.Delete(key)

	return &cp, nil
}

// ListRoleAssociations lists associations grouped by role type, optionally for a single role type.
func (b *InMemoryBackend) ListRoleAssociations(targetArn, roleType string) ([]RoleAssociationGroup, error) {
	if err := b.validateExpressTarget(targetArn); err != nil {
		return nil, err
	}

	if roleType != "" {
		if err := validateRoleType(roleType); err != nil {
			return nil, err
		}
	}

	b.mu.Lock("ListRoleAssociations")
	defer b.mu.Unlock()

	b.expressLocked()

	byType := map[string][]RoleAssociation{}

	for _, a := range b.slRoleAssociations.All() {
		if roleType == "" || a.RoleType == roleType {
			byType[a.RoleType] = append(byType[a.RoleType], *a)
		}
	}

	groups := make([]RoleAssociationGroup, 0, len(byType))

	for _, rt := range slices.Sorted(maps.Keys(byType)) {
		ps := byType[rt]
		slices.SortFunc(ps, func(x, y RoleAssociation) int { return strings.Compare(x.PrincipalArn, y.PrincipalArn) })
		groups = append(groups, RoleAssociationGroup{RoleType: rt, Principals: ps})
	}

	return groups, nil
}
