package skills

import (
	"fmt"
	"strings"
)

// Parser SKILL.md 解析器
type Parser struct{}

// NewParser 创建解析器
func NewParser() *Parser {
	return &Parser{}
}

// Parse 解析 SKILL.md 内容
func (p *Parser) Parse(content string) (*Skill, error) {
	if content == "" {
		return nil, fmt.Errorf("empty content")
	}

	skill := &Skill{}

	// 解析 frontmatter
	lines := strings.Split(content, "\n")
	inFrontmatter := false
	frontmatterEnd := 0

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		if trimmed == "---" {
			if !inFrontmatter {
				inFrontmatter = true
				continue
			}
			// frontmatter 结束
			frontmatterEnd = i + 1
			break
		}

		if inFrontmatter {
			parts := strings.SplitN(trimmed, ":", 2)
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

	// 如果没有 name，返回错误
	if skill.Name == "" {
		return nil, fmt.Errorf("missing name in frontmatter")
	}

	// 验证 name 格式
	if !isValidSkillName(skill.Name) {
		return nil, fmt.Errorf("invalid skill name: %s (must be lowercase a-z, 0-9, hyphens only)", skill.Name)
	}

	// 如果没有 description，使用第一行非空内容
	if skill.Description == "" {
		for i := frontmatterEnd; i < len(lines); i++ {
			line := strings.TrimSpace(lines[i])
			if line != "" && !strings.HasPrefix(line, "#") {
				skill.Description = line
				break
			}
		}
	}

	return skill, nil
}

// isValidSkillName 验证 Skill 名称
func isValidSkillName(name string) bool {
	if len(name) == 0 || len(name) > 64 {
		return false
	}

	for _, c := range name {
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
			return false
		}
	}

	return true
}
