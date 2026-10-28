package graphbackend

import (
	"context"
	"errors"
	"github.com/Pskuntal1248/korix/internal/dockercli"
	"github.com/Pskuntal1248/korix/internal/failure"
)

const fixedHelperReference = "python:3.12-alpine"

// The first actually executed fixed helper supplies a run-local immutable ID.
// This does not resolve a registry digest or claim cross-run reproducibility.
func (b *Backend) fixedHelperImage() (string, error) {
	if b.helperEvidenceError != nil {
		return "", b.helperEvidenceError
	}
	if b.helperImageID != "" {
		return b.helperImageID, nil
	}
	return fixedHelperReference, nil
}
func (b *Backend) observeFixedHelper(c context.Context, name, role, service string) error {
	id, e := dockercli.ContainerImage(c, b.Exec, name)
	if e != nil {
		b.helperEvidenceError = failure.New(failure.Environment, "helper_image_evidence_unavailable", errors.New("fixed helper image identity unavailable"))
		return b.helperEvidenceError
	}
	b.Images = append(b.Images, dockercli.ImageIdentity{Role: role, Service: service, Requested: fixedHelperReference, LocalID: id})
	if b.helperImageID == "" {
		b.helperImageID = id
	}
	if id != b.helperImageID {
		b.helperEvidenceError = failure.New(failure.Environment, "helper_image_evidence_unavailable", errors.New("fixed helper image changed within run"))
		return b.helperEvidenceError
	}
	return b.helperEvidenceError
}
