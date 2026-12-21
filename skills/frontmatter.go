package skills

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// checkSkillFile refuses a SKILL.md that does not start with YAML
// frontmatter whose name and description are non-empty.
func checkSkillFile(path string) error {
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return checkFrontmatter(body)
}

func checkFrontmatter(body []byte) error {
	text := string(body)
	if !strings.HasPrefix(text, "---\n") {
		return fmt.Errorf("SKILL.md needs YAML frontmatter with name and description")
	}
	rest := text[len("---\n"):]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		if strings.HasSuffix(rest, "\n---") {
			end = len(rest) - len("\n---")
		} else {
			return fmt.Errorf("SKILL.md needs YAML frontmatter with name and description")
		}
	}
	var front struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(rest[:end]), &front); err != nil {
		return fmt.Errorf("SKILL.md frontmatter is not valid YAML: %w", err)
	}
	if strings.TrimSpace(front.Name) == "" || strings.TrimSpace(front.Description) == "" {
		return fmt.Errorf("SKILL.md needs YAML frontmatter with name and description")
	}
	return nil
}
