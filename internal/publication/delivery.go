// SPDX-License-Identifier: Apache-2.0

// Package publication decides what remains to deliver from trusted approvals
// and independent registry observations. It never persists an attempt journal.
package publication

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/Masterminds/semver/v3"
	catalog "github.com/contractual-dev/contractual/internal/registry"
)

type Member struct {
	Producer, Contract, Package, Version, Digest, Registry string
}

// Observation is evidence for one exact version at the approved registry.
// ReadAuthorized must be established independently of a 404. A successful
// read requires a verified archive, not just an npm version listing.
type Observation struct {
	Status, RetryAfter                       int
	ReadAuthorized, Complete, UploadTimedOut bool
	Body                                     *Member
}

type Delivery struct {
	Approved, Proposed                 Member
	Commit, TagCommit, ReleaseID       string
	TagDisabled, Private, WriteGranted bool
	Attempt, Limit                     int
	First, DefaultExcludesBeta         bool
	BetaEvidenceRegistry, ExplicitBeta string
	Exact                              Observation
}

type Plan struct {
	Decision, Channel            string
	Uploads, Verify              []Member
	Delay                        int
	UpdateLatest, SwitchIdentity bool
}

var (
	fullSHA   = regexp.MustCompile(`^[a-f0-9]{40}([a-f0-9]{24})?$`)
	displayID = regexp.MustCompile(`^[a-f0-9]{7}-[a-z]+-[a-z]+-[a-z]+$`)
	digest    = regexp.MustCompile(`^[a-f0-9]{64}$`)
	producer  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
	contract  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

func validRegistry(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#%\\") {
		return false
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		return false
	}
	return u.Path == "" || u.Path == "/" || path.Clean(u.Path) == strings.TrimSuffix(u.Path, "/")
}

func validMember(m Member) bool {
	if !catalog.ValidateName(m.Package) || !catalog.Exact(m.Version) || strings.Contains(m.Version, "+") ||
		!digest.MatchString(m.Digest) || !contract.MatchString(m.Contract) || !validRegistry(m.Registry) {
		return false
	}
	if producer.MatchString(m.Producer) {
		return true
	}
	// Local fixture repositories must never leak into a remote registry.
	u, _ := url.Parse(m.Registry)
	return (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1") && path.IsAbs(m.Producer) &&
		path.Clean(m.Producer) == m.Producer && !strings.ContainsAny(m.Producer, "@?#\r\n")
}

// Validate checks the binding to the supplied Git evidence. The caller must
// resolve the trusted approval and, when enabled, its tag from Git each time.
func (d Delivery) Validate() bool {
	return d.Approved == d.Proposed && validMember(d.Approved) &&
		fullSHA.MatchString(d.Commit) && strings.Trim(d.Commit, "0") != "" &&
		displayID.MatchString(d.ReleaseID) && strings.HasPrefix(d.ReleaseID, d.Commit[:7]+"-") &&
		(d.TagCommit == d.Commit || d.TagDisabled && d.TagCommit == "")
}

// PlanDelivery never schedules a second write after an uncertain upload.
// A fresh, authorized absence observation is required on every invocation.
func PlanDelivery(d Delivery) Plan {
	if !d.Validate() {
		return Plan{Decision: "approval-mismatch"}
	}
	if d.Private {
		return Plan{Decision: "private"}
	}
	m, e := d.Approved, d.Exact
	check := []Member{m}
	switch {
	case e.Status == 401 || e.Status == 403:
		return Plan{Decision: "denied"}
	case e.UploadTimedOut:
		return Plan{Decision: "recheck", Verify: check}
	case e.Status == 429 || e.Status >= 500 && e.Status <= 599:
		if d.Attempt < 1 || d.Attempt >= d.Limit {
			return Plan{Decision: "unresolved"}
		}
		if e.Status == 429 {
			return Plan{Decision: "defer", Verify: check, Delay: max(1, e.RetryAfter)}
		}
		return Plan{Decision: "retry", Verify: check}
	case !e.ReadAuthorized || !e.Complete:
		return Plan{Decision: "unresolved"}
	case e.Status == 200 && e.Body != nil:
		if *e.Body == m {
			return Plan{Decision: "skip"}
		}
		observed := *e.Body
		observed.Digest = m.Digest
		if observed != m {
			return Plan{Decision: "identity-conflict"}
		}
		return Plan{Decision: "content-conflict"}
	case e.Status != 404 || e.Body != nil:
		return Plan{Decision: "unresolved"}
	case !d.WriteGranted:
		return Plan{Decision: "pending"}
	}
	channel := ""
	version, _ := semver.StrictNewVersion(m.Version)
	if pre := version.Prerelease(); pre != "" {
		if !strings.HasPrefix(pre, "beta.") || d.First && (d.BetaEvidenceRegistry != m.Registry || !d.DefaultExcludesBeta || d.ExplicitBeta != m.Version) {
			return Plan{Decision: "unsupported-channel"}
		}
		channel = "beta"
	}
	// An exact-version upload is never authority to move latest.
	return Plan{Decision: "upload", Uploads: check, Verify: check, Channel: channel}
}
