package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GetGitInfo 获取 Git 信息
func GetGitInfo(repoPath string) (*GitInfo, error) {
	// 检查是否是 Git 仓库
	gitDir := filepath.Join(repoPath, ".git")
	if _, err := os.Stat(gitDir); os.IsNotExist(err) {
		return nil, nil
	}

	info := &GitInfo{}

	// 获取当前分支
	branch, err := execCommand(repoPath, "git", "rev-parse", "--abbrev-ref", "HEAD")
	if err == nil {
		info.Branch = strings.TrimSpace(branch)
	}

	// 检查是否有未提交的更改
	status, err := execCommand(repoPath, "git", "status", "--porcelain")
	if err == nil {
		info.IsDirty = len(strings.TrimSpace(status)) > 0
	}

	// 获取远程 URL
	remote, err := execCommand(repoPath, "git", "remote", "get-url", "origin")
	if err == nil {
		info.RemoteURL = strings.TrimSpace(remote)
	}

	// 获取 HEAD 提交
	commit, err := execCommand(repoPath, "git", "rev-parse", "HEAD")
	if err == nil {
		info.HeadCommit = strings.TrimSpace(commit)
	}

	return info, nil
}

// execCommand 执行命令
func execCommand(dir string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	return string(output), err
}
