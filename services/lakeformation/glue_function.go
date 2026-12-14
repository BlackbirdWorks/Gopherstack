package lakeformation

import (
	"fmt"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	defaultGlueSessionSeconds = 86400
	glueFunctionARNParts      = 6
	glueFunctionPathSegments  = 2
	sessionContextIDLen       = 32
)

// GlueFunctionSession is a session context created for a set of Glue user-defined functions.
type GlueFunctionSession struct {
	Expiration   time.Time `json:"Expiration"`
	ID           string    `json:"Id"`
	FunctionArns []string  `json:"FunctionArns"`
}

func glueSessionKeyFn(v *GlueFunctionSession) string { return v.ID }

func validateUserDefinedFunctionArn(arn string) error {
	parts := strings.SplitN(arn, ":", glueFunctionARNParts)
	if len(parts) != glueFunctionARNParts || parts[0] != "arn" || parts[2] != "glue" || parts[3] == "" ||
		parts[4] == "" {
		return fmt.Errorf("%q is not a valid user-defined function ARN: %w", arn, ErrValidation)
	}

	resource, ok := strings.CutPrefix(parts[5], "userDefinedFunction/")
	segments := strings.Split(resource, "/")

	if !ok || len(segments) != glueFunctionPathSegments || segments[0] == "" || segments[1] == "" {
		return fmt.Errorf("%q is not a valid user-defined function ARN: %w", arn, ErrValidation)
	}

	return nil
}

// GetGlueFunctionSessionContext records a session context covering the given function ARNs.
func (b *InMemoryBackend) GetGlueFunctionSessionContext(
	arns []string, durationSeconds *int32,
) (*GlueFunctionSession, error) {
	if len(arns) == 0 {
		return nil, fmt.Errorf("user defined function arns are required: %w", ErrValidation)
	}

	for _, a := range arns {
		if err := validateUserDefinedFunctionArn(a); err != nil {
			return nil, err
		}
	}

	seconds := int32(defaultGlueSessionSeconds)
	if durationSeconds != nil {
		seconds = *durationSeconds
	}

	if seconds <= 0 {
		return nil, fmt.Errorf("duration seconds must be positive: %w", ErrValidation)
	}

	now := time.Now().UTC()

	b.mu.Lock("GetGlueFunctionSessionContext")
	defer b.mu.Unlock()

	for _, s := range b.glueSessions.All() {
		if !s.Expiration.After(now) {
			b.glueSessions.Delete(s.ID)
		}
	}

	s := &GlueFunctionSession{
		ID:           awsid.NewN("", sessionContextIDLen),
		FunctionArns: append([]string(nil), arns...),
		Expiration:   now.Add(time.Duration(seconds) * time.Second),
	}
	b.glueSessions.Put(s)

	cp := *s
	cp.FunctionArns = append([]string(nil), s.FunctionArns...)

	return &cp, nil
}

// GetTemporaryGlueFunctionCredentials returns credentials scoped to one Glue user-defined function.
func (b *InMemoryBackend) GetTemporaryGlueFunctionCredentials(functionArn string) (*TemporaryCredentials, error) {
	if err := validateUserDefinedFunctionArn(functionArn); err != nil {
		return nil, err
	}

	return b.GetTemporaryCredentials(nil), nil
}
