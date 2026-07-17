package skills

// Skill Skill 数据结构
type Skill struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Version     string            `json:"version,omitempty"`
	Author      string            `json:"author,omitempty"`
	Tags        []string          `json:"tags,omitempty"`
	Tools       []SkillTool       `json:"tools,omitempty"`
	Commands    []SkillCommand    `json:"commands,omitempty"`
	Prompts     []PromptTemplate  `json:"prompts,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	FilePath    string            `json:"file_path,omitempty"`
	BaseDir     string            `json:"base_dir,omitempty"`
}

// SkillTool Skill 工具
type SkillTool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Parameters  string `json:"parameters,omitempty"`
}

// SkillCommand Skill 命令
type SkillCommand struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Usage       string `json:"usage,omitempty"`
}

// PromptTemplate Prompt 模板
type PromptTemplate struct {
	Name     string `json:"name"`
	Template string `json:"template"`
}
