// SPDX-License-Identifier: Apache-2.0

package publication

import "bytes"

// Result carries the verified local archive separately from evidence that a
// particular registry has stored that version. Either can be available alone.
type Result struct {
	Member                                      Member
	Registry, Audience                          string
	Archive                                     []byte
	Verified, WriteGranted, Private, Restricted bool
}

type Finalization struct {
	ReleaseID, ReleaseURL, Event string
	GitHubEnabled                bool
	Results                      []Result
}

type Work struct {
	Status, Required, ReleaseURL, AudienceNotes string
	Attachments                                 map[string][]byte
	Pending, Uploads                            []Member
	Warnings                                    []string
	Repack                                      bool
}

// Reconcile describes remaining registry work and optional release assets.
// The registry writer still has to re-read every exact version. A candidate
// upload in this report is not an authorization to write.
func Reconcile(in Finalization) Work {
	out := Work{Status: "complete", ReleaseURL: in.ReleaseURL}
	if !displayID.MatchString(in.ReleaseID) || len(in.Results) == 0 {
		return Work{Status: "blocked"}
	}
	seen := make(map[string]bool)
	for _, r := range in.Results {
		m := r.Member
		if m.Package == "" && m.Registry == "" {
			continue
		}
		if !validMember(m) || seen[m.Package] || r.Private || m.Producer != in.Results[0].Member.Producer {
			return Work{Status: "blocked"}
		}
		seen[m.Package] = true
		if r.Registry != "verified" {
			out.Status = "incomplete"
			out.Pending = append(out.Pending, m)
			if r.Registry == "confirmed-absent" && r.WriteGranted && r.Verified && len(r.Archive) > 0 {
				out.Uploads = append(out.Uploads, m)
			}
		}
		if in.GitHubEnabled && in.ReleaseURL == "" && r.Audience == "authorized" && r.Verified && len(r.Archive) > 0 {
			if out.Attachments == nil {
				out.Attachments = make(map[string][]byte)
			}
			out.Attachments[m.Package] = bytes.Clone(r.Archive)
		}
	}
	if len(out.Pending) != 0 {
		out.AudienceNotes = "Registry delivery is incomplete."
	}
	if !in.GitHubEnabled {
		return out
	}
	switch in.Event {
	case "":
		if in.ReleaseURL == "" {
			out.Status, out.Required = "incomplete", "announce"
		}
	case "announcement-failed":
		out.Status, out.Required = "incomplete", "announce"
	case "notes-failed":
		out.Status, out.Required = "incomplete", "update-notes"
	case "transfer-failed":
		out.Warnings = []string{"optional archive transfer failed"}
	default:
		// Unknown finalization evidence cannot authorize an attachment.
		return Work{Status: "blocked", ReleaseURL: in.ReleaseURL}
	}
	if in.Event != "" {
		out.Attachments = nil
	}
	return out
}
