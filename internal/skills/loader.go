package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Loader Skill 加载器
type Loader struct {
	mu     sync.RWMutex
	skills map[string]*Skill
	paths  []string
}

// NewLoader 创建加载器
func NewLoader(paths []string) *Loader {
	return &Loader{
		skills: make(map[string]*Skill),
		paths:  paths,
	}
}

// LoadAll 加载所有 Skill
func (l *Loader) LoadAll() error {
	for _, path := range l.paths {
		if err := l.loadFromPath(path); err != nil {
			GetLogger().Printf("Failed to load skills from %s: %v", path, err)
			continue
		}
	}
	return nil
}

// loadFromPath 从路径加载 Skill
func (l *Loader) loadFromPath(path string) error {
	// 展开 ~
	expandedPath, err := expandPath(path)
	if err != nil {
		return err
	}

	// 检查目录是否存在
	info, err := os.Stat(expandedPath)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("path is not a directory: %s", expandedPath)
	}

	// 扫描目录
	entries, err := os.ReadDir(expandedPath)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		skillDir := filepath.Join(expandedPath, entry.Name())
		if err := l.loadSkill(skillDir); err != nil {
			GetLogger().Printf("Failed to load skill %s: %v", entry.Name(), err)
			continue
		}
	}

	return nil
}

// loadSkill 加载单个 Skill
func (l *Loader) loadSkill(dir string) error {
	// 查找 SKILL.md 文件
	skillFile := filepath.Join(dir, "SKILL.md")
	if _, err := os.Stat(skillFile); os.IsNotExist(err) {
		// 没有 SKILL.md，跳过
		return nil
	}

	// 读取 SKILL.md
	data, err := os.ReadFile(skillFile)
	if err != nil {
		return fmt.Errorf("read SKILL.md: %w", err)
	}

	// 解析 Skill
	skill, err := ParseSkill(string(data))
	if err != nil {
		return fmt.Errorf("parse SKILL.md: %w", err)
	}

	skill.FilePath = skillFile
	skill.BaseDir = dir

	// 注册 Skill
	l.mu.Lock()
	l.skills[skill.Name] = skill
	l.mu.Unlock()

	return nil
}

// Get 获取 Skill
func (l *Loader) Get(name string) (*Skill, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	skill, exists := l.skills[name]
	if !exists {
		return nil, fmt.Errorf("skill %s not found", name)
	}
	return skill, nil
}

// List 列出所有 Skill
func (l *Loader) List() []*Skill {
	l.mu.RLock()
	defer l.mu.RUnlock()

	skills := make([]*Skill, 0, len(l.skills))
	for _, skill := range l.skills {
		skills = append(skills, skill)
	}
	return skills
}

// expandPath 展开路径
func expandPath(path string) (string, error) {
	if len(path) == 0 {
		return path, nil
	}

	if path[0] == '~' {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[1:]), nil
	}

	return path, nil
}

// ParseSkill 解析 SKILL.md
func ParseSkill(content string) (*Skill, error) {
	skill := &Skill{}

	// 简单解析 frontmatter
	lines := strings.Split(content, "\n")
	inFrontmatter := false

	for _, line := range lines {
		line = strings.TrimSpace(line)

		if line == "---" {
			inFrontmatter = !inFrontmatter
			continue
		}

		if inFrontmatter {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				key := strings.TrimSpace(parts[0])
				value := strings.TrimSpace(parts[1])

				switch key {
				case "name":
					skill.Name = value
				case "description":
					skill.Description = value
				case "version":
					skill.Version = value
				case "author":
					skill.Author = value
				case "tags":
					skill.Tags = strings.Split(value, ",")
					for i := range skill.Tags {
						skill.Tags[i] = strings.TrimSpace(skill.Tags[i])
					}
				}
			}
		}
	}

	// 如果没有 name，使用目录名
	if skill.Name == "" {
		skill.Name = "unknown"
	}

	// 如果没有 description，使用内容
	if skill.Description == "" {
		skill.Description = content
		if len(skill.Description) > 100 {
			skill.Description = skill.Description[:100] + "..."
		}
	}

	return skill, nil
}
