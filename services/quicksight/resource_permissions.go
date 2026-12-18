package quicksight

import (
	"fmt"
	"strings"
)

const (
	serviceRoleQuickSightManaged = "QUICKSIGHT_MANAGED"
	serviceRoleCustomerManaged   = "CUSTOMER_MANAGED"

	iamRoleArnParts = 6
)

type storedResourcePermissions struct {
	AccountID              string `json:"accountId"`
	RoleType               string `json:"roleType"`
	CustomerManagedRoleArn string `json:"customerManagedRoleArn,omitempty"`
}

// ResourcePermissionsRole is the service role QuickSight uses to reach account resources.
type ResourcePermissionsRole struct {
	RoleType               string
	CustomerManagedRoleArn string
}

// DescribeResourcePermissions returns the account's service role; QUICKSIGHT_MANAGED until one is set.
func (b *InMemoryBackend) DescribeResourcePermissions() ResourcePermissionsRole {
	b.mu.RLock("DescribeResourcePermissions")
	defer b.mu.RUnlock()

	if p, ok := b.resourcePermissions.Get(b.accountID); ok {
		return ResourcePermissionsRole{RoleType: p.RoleType, CustomerManagedRoleArn: p.CustomerManagedRoleArn}
	}

	return ResourcePermissionsRole{RoleType: serviceRoleQuickSightManaged}
}

// UpdateResourcePermissions sets the customer-managed service role.
func (b *InMemoryBackend) UpdateResourcePermissions(roleType, roleArn string) (ResourcePermissionsRole, error) {
	if roleType != serviceRoleCustomerManaged {
		return ResourcePermissionsRole{}, fmt.Errorf(
			"%w: RoleType must be %s",
			ErrValidation,
			serviceRoleCustomerManaged,
		)
	}

	parts := strings.SplitN(roleArn, ":", iamRoleArnParts)
	if len(parts) != iamRoleArnParts || parts[0] != keyArnLower || parts[2] != "iam" ||
		!strings.HasPrefix(parts[5], "role/") {
		return ResourcePermissionsRole{}, fmt.Errorf(
			"%w: CustomerManagedRoleArn must be an IAM role ARN",
			ErrValidation,
		)
	}

	b.mu.Lock("UpdateResourcePermissions")
	defer b.mu.Unlock()

	b.resourcePermissions.Put(&storedResourcePermissions{
		AccountID: b.accountID, RoleType: roleType, CustomerManagedRoleArn: roleArn,
	})

	return ResourcePermissionsRole{RoleType: roleType, CustomerManagedRoleArn: roleArn}, nil
}
