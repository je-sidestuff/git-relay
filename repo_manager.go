package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ManageRepository monitors a git repository and automatically syncs changes.
// It returns when stop is closed.
func ManageRepository(repoPath string, broadcast chan Event, stop <-chan struct{}) error {
	// Validate that the path exists and is a directory
	if err := validateRepository(repoPath); err != nil {
		return fmt.Errorf("invalid repository path: %w", err)
	}

	log.Printf("Starting git relay monitor for repository: %s", repoPath)
	log.Printf("Polling interval: %d seconds", pollIntervalSeconds)

	ticker := time.NewTicker(pollIntervalSeconds * time.Second)
	defer ticker.Stop()

	// Run initial sync
	if err := syncRepository(repoPath, broadcast); err != nil {
		log.Printf("Error during initial sync: %v", err)
	}

	for {
		select {
		case <-stop:
			log.Printf("Stopping monitor for repository: %s", repoPath)
			return nil
		case <-ticker.C:
			if err := syncRepository(repoPath, broadcast); err != nil {
				log.Printf("Error syncing repository: %v", err)
			}
		}
	}
}

// validateRepository checks if the path is a valid git repository
func validateRepository(repoPath string) error {
	absPath, err := filepath.Abs(repoPath)
	if err != nil {
		return fmt.Errorf("failed to resolve absolute path: %w", err)
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return fmt.Errorf("path does not exist: %w", err)
	}

	if !info.IsDir() {
		return fmt.Errorf("path is not a directory")
	}

	// Check if it's a git repository
	gitDir := filepath.Join(absPath, ".git")
	if _, err := os.Stat(gitDir); os.IsNotExist(err) {
		return fmt.Errorf("not a git repository (no .git directory found)")
	}

	return nil
}

// syncRepository handles the sync logic for the repository
func syncRepository(repoPath string, broadcast chan Event) error {
	stateMu.Lock()
	prevErr := status.LastError
	stateMu.Unlock()

	err := doSync(repoPath, broadcast)
	recordSync(err)
	// Only announce an error when it is new, not every poll while it persists.
	if err != nil && err.Error() != prevErr {
		broadcast <- Event{Type: "error", Timestamp: time.Now(), Message: err.Error()}
	}
	return err
}

func doSync(repoPath string, broadcast chan Event) error {
	log.Printf("Checking repository status...")

	// First, fetch remote changes to update remote tracking branches
	if err := fetchRemote(repoPath); err != nil {
		return fmt.Errorf("failed to fetch remote: %w", err)
	}

	// Check for remote changes
	hasRemoteChanges, err := checkRemoteChanges(repoPath)
	if err != nil {
		return fmt.Errorf("failed to check remote changes: %w", err)
	}

	if hasRemoteChanges {
		log.Printf("Remote changes detected, pulling...")
		if err := pullChanges(repoPath); err != nil {
			return fmt.Errorf("failed to pull changes: %w", err)
		}
		log.Printf("Successfully pulled remote changes")

		// Broadcast pull event
		broadcast <- Event{
			Type:      "pull",
			Timestamp: time.Now(),
			Message:   "Successfully pulled remote changes",
		}
	}

	// Check for local changes
	hasLocalChanges, err := checkLocalChanges(repoPath)
	if err != nil {
		return fmt.Errorf("failed to check local changes: %w", err)
	}

	if hasLocalChanges {
		log.Printf("Local changes detected, committing and pushing...")
		if err := stageAndCommit(repoPath); err != nil {
			return fmt.Errorf("failed to stage and commit: %w", err)
		}
		if err := pushChanges(repoPath); err != nil {
			return fmt.Errorf("failed to push changes: %w", err)
		}
		log.Printf("Successfully pushed local changes")

		// Broadcast push event
		broadcast <- Event{
			Type:      "push",
			Timestamp: time.Now(),
			Message:   "Successfully pushed local changes",
		}
	}

	if !hasRemoteChanges && !hasLocalChanges {
		log.Printf("No changes detected")
	}

	return nil
}

// fetchRemote fetches updates from the remote repository
func fetchRemote(repoPath string) error {
	cmd := exec.Command("git", "fetch", "origin")
	cmd.Dir = repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git fetch failed: %w, output: %s", err, string(output))
	}
	return nil
}

// checkRemoteChanges checks if there are changes in the remote that need to be pulled
func checkRemoteChanges(repoPath string) (bool, error) {
	// Compare local branch with remote
	cmd := exec.Command("git", "rev-list", "--count", "main..origin/main")
	cmd.Dir = repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return false, fmt.Errorf("failed to check remote changes: %w, output: %s", err, string(output))
	}

	count := strings.TrimSpace(string(output))
	return count != "0", nil
}

// checkLocalChanges checks if there are uncommitted local changes
func checkLocalChanges(repoPath string) (bool, error) {
	cmd := exec.Command("git", "status", "--porcelain")
	cmd.Dir = repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return false, fmt.Errorf("git status failed: %w, output: %s", err, string(output))
	}

	// If output is not empty, there are changes
	return len(strings.TrimSpace(string(output))) > 0, nil
}

// stageAndCommit stages all changes and creates a commit
func stageAndCommit(repoPath string) error {
	// Stage all changes
	cmd := exec.Command("git", "add", "-A")
	cmd.Dir = repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git add failed: %w, output: %s", err, string(output))
	}

	// Create commit with timestamp
	commitMsg := fmt.Sprintf("Auto-commit: %s", time.Now().Format("2006-01-02 15:04:05"))
	cmd = exec.Command("git", "commit", "-m", commitMsg)
	cmd.Dir = repoPath
	output, err = cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git commit failed: %w, output: %s", err, string(output))
	}

	return nil
}

// pullChanges pulls changes from the remote repository
func pullChanges(repoPath string) error {
	cmd := exec.Command("git", "pull")
	cmd.Dir = repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git pull failed: %w, output: %s", err, string(output))
	}

	return nil
}

// pushChanges pushes local commits to the remote repository
func pushChanges(repoPath string) error {
	cmd := exec.Command("git", "push")
	cmd.Dir = repoPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git push failed: %w, output: %s", err, string(output))
	}

	return nil
}
