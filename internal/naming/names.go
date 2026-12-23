package naming

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
)

var identifier = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// GoField returns the exported Go name for an ASCII field identifier
func GoField(name string) string {
	if name == "" {
		return ""
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// FieldNames indexes source fields by their generated Go names
type FieldNames map[string]string

func (names FieldNames) Add(section, name string) error {
	if !identifier.MatchString(name) {
		return fmt.Errorf("invalid %s field name %q", section, name)
	}
	key := GoField(name)
	if previous, ok := names[key]; ok {
		if previous == name {
			return fmt.Errorf("duplicate %s field %q", section, name)
		}
		return fmt.Errorf("%s fields %q and %q collide after Go name normalization", section, previous, name)
	}
	names[key] = name
	return nil
}

// ResourceNames checks source uniqueness across kinds and generated names within each kind
type ResourceNames struct {
	source    map[string]bool
	generated map[string]string
}

func NewResourceNames() ResourceNames {
	return ResourceNames{source: map[string]bool{}, generated: map[string]string{}}
}

func (names ResourceNames) Add(kind, name string) error {
	if !identifier.MatchString(name) {
		return fmt.Errorf("invalid %s name %q", kind, name)
	}
	if names.source[name] {
		return fmt.Errorf("resources %q and %q use the same name", name, name)
	}
	key := kind + ":" + KubernetesPart(name)
	if previous, exists := names.generated[key]; exists {
		return fmt.Errorf("resources %q and %q collide after Kubernetes name normalization", previous, name)
	}
	names.source[name] = true
	names.generated[key] = name
	return nil
}

// KubernetesPart normalizes a resource identifier for generated Kubernetes names
func KubernetesPart(name string) string {
	var output strings.Builder
	separator := false
	for _, c := range name {
		if c == '_' {
			separator = true
			continue
		}
		upper := c >= 'A' && c <= 'Z'
		if output.Len() > 0 && (upper || separator) {
			output.WriteByte('-')
		}
		separator = false
		if upper {
			c += 'a' - 'A'
		}
		output.WriteRune(c)
	}
	part := output.String()
	if len(part) <= 63 {
		return part
	}
	digest := sha256.Sum256([]byte(part))
	return fmt.Sprintf("%s-%x", strings.TrimRight(part[:46], "-"), digest[:8])
}
