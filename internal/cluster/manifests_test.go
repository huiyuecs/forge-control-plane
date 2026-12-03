package cluster

import (
	"io"
	"io/fs"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	yaml "k8s.io/apimachinery/pkg/util/yaml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeploymentManifestsParseAndPreserveLiveStatus(t *testing.T) {
	err := filepath.WalkDir("../../deploy", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		decoder := yaml.NewYAMLOrJSONDecoder(file, 4096)
		for {
			var obj unstructured.Unstructured
			err = decoder.Decode(&obj)
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			if len(obj.Object) == 0 {
				continue
			}
			if obj.GetAPIVersion() == "" || obj.GetKind() == "" {
				t.Fatalf("%s: missing Kubernetes type metadata", path)
			}
			if obj.GetKind() == "CustomResourceDefinition" {
				versions, _, _ := unstructured.NestedSlice(obj.Object, "spec", "versions")
				v := versions[0].(map[string]any)
				for _, field := range []string{"approved", "message", "resources", "phase"} {
					if _, ok, _ := unstructured.NestedFieldNoCopy(v, "schema", "openAPIV3Schema", "properties", "status", "properties", field); !ok {
						t.Fatalf("CRD drops status.%s", field)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
