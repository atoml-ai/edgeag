package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSkill(t *testing.T) {
	// 创建 Skill
	skill := &Skill{
		Name:        "test-skill",
		Description: "A test skill",
		Version:     "1.0.0",
		Author:      "Test Author",
		Tags:        []string{"test", "example"},
		Tools: []SkillTool{
			{Name: "test_tool", Description: "A test tool"},
		},
		Commands: []SkillCommand{
			{Name: "test_cmd", Description: "A test command"},
		},
		Prompts: []PromptTemplate{
			{Name: "test_prompt", Template: "Test template"},
		},
	}

	// 测试基本信息
	if skill.Name != "test-skill" {
		t.Errorf("expected name test-skill, got %s", skill.Name)
	}

	if skill.Description != "A test skill" {
		t.Errorf("expected description 'A test skill', got '%s'", skill.Description)
	}

	if skill.Version != "1.0.0" {
		t.Errorf("expected version 1.0.0, got %s", skill.Version)
	}

	if skill.Author != "Test Author" {
		t.Errorf("expected author 'Test Author', got '%s'", skill.Author)
	}

	if len(skill.Tags) != 2 {
		t.Errorf("expected 2 tags, got %d", len(skill.Tags))
	}

	if len(skill.Tools) != 1 {
		t.Errorf("expected 1 tool, got %d", len(skill.Tools))
	}

	if len(skill.Commands) != 1 {
		t.Errorf("expected 1 command, got %d", len(skill.Commands))
	}

	if len(skill.Prompts) != 1 {
		t.Errorf("expected 1 prompt, got %d", len(skill.Prompts))
	}

	t.Log("Skill test passed")
}

func TestParser(t *testing.T) {
	parser := NewParser()

	// 测试解析有效内容
	content := `---
name: test-skill
description: A test skill
version: 1.0.0
author: Test Author
tags: test, example
---

This is the skill content.
`
	skill, err := parser.Parse(content)
	if err != nil {
		t.Fatalf("failed to parse skill: %v", err)
	}

	if skill.Name != "test-skill" {
		t.Errorf("expected name test-skill, got %s", skill.Name)
	}

	if skill.Description != "A test skill" {
		t.Errorf("expected description 'A test skill', got '%s'", skill.Description)
	}

	if skill.Version != "1.0.0" {
		t.Errorf("expected version 1.0.0, got %s", skill.Version)
	}

	if skill.Author != "Test Author" {
		t.Errorf("expected author 'Test Author', got '%s'", skill.Author)
	}

	if len(skill.Tags) != 2 {
		t.Errorf("expected 2 tags, got %d", len(skill.Tags))
	}

	// 测试解析没有 description 的内容
	content = `---
name: test-skill
---

This is the skill content.
`
	skill, err = parser.Parse(content)
	if err != nil {
		t.Fatalf("failed to parse skill: %v", err)
	}

	if skill.Description != "This is the skill content." {
		t.Errorf("expected description from content, got '%s'", skill.Description)
	}

	// 测试解析空内容
	_, err = parser.Parse("")
	if err == nil {
		t.Error("expected error for empty content")
	}

	// 测试解析没有 name 的内容
	content = `---
description: A test skill
---
`
	_, err = parser.Parse(content)
	if err == nil {
		t.Error("expected error for missing name")
	}

	// 测试解析无效 name 的内容
	content = `---
name: Invalid Name
description: A test skill
---
`
	_, err = parser.Parse(content)
	if err == nil {
		t.Error("expected error for invalid name")
	}

	t.Log("Parser test passed")
}

func TestLoader(t *testing.T) {
	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "skills-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// 创建 Skill 目录
	skillDir := filepath.Join(tmpDir, "test-skill")
	if err := os.MkdirAll(skillDir, 0755); err != nil {
		t.Fatalf("failed to create skill dir: %v", err)
	}

	// 创建 SKILL.md
	skillContent := `---
name: test-skill
description: A test skill
version: 1.0.0
---

This is the test skill.
`
	skillFile := filepath.Join(skillDir, "SKILL.md")
	if err := os.WriteFile(skillFile, []byte(skillContent), 0644); err != nil {
		t.Fatalf("failed to write SKILL.md: %v", err)
	}

	// 创建加载器
	loader := NewLoader([]string{tmpDir})

	// 测试加载
	if err := loader.LoadAll(); err != nil {
		t.Fatalf("failed to load skills: %v", err)
	}

	// 测试获取
	skill, err := loader.Get("test-skill")
	if err != nil {
		t.Fatalf("failed to get skill: %v", err)
	}

	if skill.Name != "test-skill" {
		t.Errorf("expected name test-skill, got %s", skill.Name)
	}

	// 测试获取不存在的 Skill
	_, err = loader.Get("nonexistent")
	if err == nil {
		t.Error("expected error when getting nonexistent skill")
	}

	// 测试列出
	skills := loader.List()
	if len(skills) != 1 {
		t.Errorf("expected 1 skill, got %d", len(skills))
	}

	t.Log("Loader test passed")
}

func TestIsValidSkillName(t *testing.T) {
	// 测试有效名称
	validNames := []string{
		"test",
		"test-skill",
		"test-skill-123",
		"a",
		"123",
	}

	for _, name := range validNames {
		if !isValidSkillName(name) {
			t.Errorf("expected valid name: %s", name)
		}
	}

	// 测试无效名称
	invalidNames := []string{
		"",
		"Test",
		"test_skill",
		"test skill",
		"test@skill",
		"test.skill",
	}

	for _, name := range invalidNames {
		if isValidSkillName(name) {
			t.Errorf("expected invalid name: %s", name)
		}
	}

	t.Log("IsValidSkillName test passed")
}
