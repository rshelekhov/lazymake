package cli

import (
	"errors"

	"go.yaml.in/yaml/v3"
)

var errInvalidConfig = errors.New("invalid .lazymake.yaml")

// Decoding a mapping into a struct makes yaml.v3 compare every pair of
// keys and allocate an error per duplicate pair. Read the syntax tree and
// decode only scalar keys and the selected value, including YAML merges.
func inspectionConfigPath(data []byte) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return "", errInvalidConfig
	}
	if len(doc.Content) == 0 || doc.Content[0].ShortTag() == "!!null" {
		return "", nil
	}
	value, err := makefileSetting(doc.Content[0], make(map[*yaml.Node]bool))
	if err != nil || value == nil {
		return "", err
	}
	return configScalar(value)
}

func configScalar(node *yaml.Node) (string, error) {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if node.Kind == yaml.ScalarNode && node.Tag == "!!str" {
		return node.Value, nil
	}
	var text string
	if node.Kind != yaml.ScalarNode || node.Decode(&text) != nil {
		return "", errInvalidConfig
	}
	return text, nil
}

// Explicit keys take precedence over merged keys. Earlier maps win in a
// merge sequence, so a completed map never needs to be expanded again.
func makefileSetting(node *yaml.Node, visited map[*yaml.Node]bool) (*yaml.Node, error) {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if node.Kind != yaml.MappingNode {
		return nil, errInvalidConfig
	}
	if done, seen := visited[node]; seen {
		if !done {
			return nil, errInvalidConfig // cyclic merge
		}
		return nil, nil
	}
	visited[node] = false
	value, merges, err := configFields(node)
	if err != nil {
		return nil, err
	}
	for _, mapping := range merges {
		inherited, err := makefileSetting(mapping, visited)
		if err != nil {
			return nil, err
		}
		if value == nil {
			value = inherited
		}
	}
	visited[node] = true
	return value, nil
}

func configFields(node *yaml.Node) (value *yaml.Node, merges []*yaml.Node, err error) {
	seen := make(map[string]bool)
	for i := 0; i < len(node.Content); i += 2 {
		key, field := node.Content[i], node.Content[i+1]
		name, err := configScalar(key)
		if err != nil || seen[name] {
			return nil, nil, errInvalidConfig
		}
		seen[name] = true
		switch {
		case name == "makefile":
			value = field
		case name == "<<" && key.ShortTag() == "!!merge":
			merges = []*yaml.Node{field}
			if field.Kind == yaml.SequenceNode {
				merges = field.Content
			}
		}
	}
	return value, merges, nil
}
