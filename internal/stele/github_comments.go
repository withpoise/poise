package stele

import (
	"fmt"
	"path/filepath"
	"strings"
)

// GitHubCommentMapping is how a pull request's review comments map to the
// behavior they discuss. It holds no comment body.
type GitHubCommentMapping struct {
	Partial bool                  `json:"partial"`
	Items   []GitHubMappedComment `json:"items"`
}

// GitHubMappedComment is one review comment on a specification file.
type GitHubMappedComment struct {
	ID             int64  `json:"id"`
	URL            string `json:"url"`
	Author         string `json:"author"`
	Path           string `json:"path"`
	Line           int    `json:"line"`
	VerificationID string `json:"verificationId,omitempty"`
	State          string `json:"state"`
}

// githubReviewComment is the part of a review comment publishing reads.
type githubReviewComment struct {
	ID        int64  `json:"id"`
	URL       string `json:"html_url"`
	Path      string `json:"path"`
	Line      *int   `json:"line"`
	Side      string `json:"side"`
	CommitID  string `json:"commit_id"`
	InReplyTo int64  `json:"in_reply_to_id"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
}

// specSourceRange is where a requirement or scenario is written.
type specSourceRange struct {
	id       string
	start    int
	end      int
	scenario bool
}

// isSpecificationPath reports whether a slash path is a specification file.
func isSpecificationPath(path string) bool {
	return strings.HasSuffix(path, "/spec.md") && (strings.HasPrefix(path, "openspec/specs/") ||
		(strings.HasPrefix(path, "openspec/changes/") && strings.Contains(path, "/specs/")))
}

// specificationRanges reads the requirement and scenario ranges of one
// specification file, the ranges review snapshots carry.
func specificationRanges(root, path string) []specSourceRange {
	requirements, _, _, _, err := parseSpecFile(diskFiles{}, filepath.Join(root, filepath.FromSlash(path)), path, "")
	if err != nil {
		return nil
	}
	ranges := make([]specSourceRange, 0)
	for _, requirement := range requirements {
		ranges = append(ranges, specSourceRange{
			id: requirement.ID, start: requirement.Source.Line,
			end: requirement.endLine,
		})
		for _, scenario := range requirement.Scenarios {
			ranges = append(ranges, specSourceRange{
				id: scenario.ID, start: scenario.Source.Line, end: scenario.endLine, scenario: true,
			})
		}
	}
	return ranges
}

// mapComment maps one root comment: to the scenario whose block holds its
// line, else the requirement, else the file; at another commit or without
// a line it is outdated.
func mapComment(root, head string, comment githubReviewComment,
	files map[string][]specSourceRange,
) GitHubMappedComment {
	mapped := GitHubMappedComment{
		ID: comment.ID, URL: comment.URL, Author: comment.User.Login, Path: comment.Path,
		State: "outdated",
	}
	if comment.Line == nil || comment.CommitID != head || comment.Side == "LEFT" {
		return mapped
	}
	mapped.Line, mapped.State = *comment.Line, "file"
	ranges, read := files[comment.Path]
	if !read {
		ranges = specificationRanges(root, comment.Path)
		files[comment.Path] = ranges
	}
	for _, scenarios := range []bool{true, false} {
		for _, candidate := range ranges {
			if candidate.scenario == scenarios && candidate.id != "" && candidate.start <= mapped.Line &&
				mapped.Line <= candidate.end {
				mapped.VerificationID, mapped.State = candidate.id, "mapped"
				return mapped
			}
		}
	}
	return mapped
}

// mapReviewComments reads a pull request's review comments, at most 3,000,
// and maps those on specification files; replies map like their root.
//
// @implements req.githubintegration.3bb679ca6d7d
func (client *githubClient) mapReviewComments(number int, head, root string) (GitHubCommentMapping, error) {
	mapping := GitHubCommentMapping{Items: []GitHubMappedComment{}}
	comments := make([]githubReviewComment, 0)
	for page := 1; ; page++ {
		var batch []githubReviewComment
		link, err := client.call("GET", fmt.Sprintf("/repos/%s/pulls/%d/comments?per_page=100&page=%d",
			client.repository, number, page), nil, &batch)
		if err != nil {
			return mapping, err
		}
		comments = append(comments, batch...)
		if !nextPage(link) {
			break
		}
		if page == githubPageLimit {
			mapping.Partial = true
			break
		}
	}
	roots := make(map[int64]GitHubMappedComment)
	files := make(map[string][]specSourceRange)
	for _, comment := range comments {
		if !isSpecificationPath(comment.Path) {
			continue
		}
		mapped := mapComment(root, head, comment, files)
		if parent, found := roots[comment.InReplyTo]; found {
			mapped.VerificationID, mapped.State, mapped.Line = parent.VerificationID, parent.State, parent.Line
		}
		roots[comment.ID] = mapped
		mapping.Items = append(mapping.Items, mapped)
	}
	return mapping, nil
}
