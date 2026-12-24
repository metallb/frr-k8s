// SPDX-License-Identifier:Apache-2.0

package v1beta1

import (
	"os"
	"path/filepath"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"sigs.k8s.io/yaml"
)

// TestCRDFormatsAreRecognized ensures the generated CRDs only set a format on
// scalar types. The API server ignores a format set on other types (for
// example an array, where it must be set on the items instead), so no
// validation happens, and since Kubernetes 1.34 it reports it as an
// "unrecognized format" warning when the CRD is created or updated.
func TestCRDFormatsAreRecognized(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "config", "crd", "bases", "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no CRD files found")
	}

	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		crd := apiextensionsv1.CustomResourceDefinition{}
		if err := yaml.Unmarshal(data, &crd); err != nil {
			t.Fatalf("failed to parse %s: %v", f, err)
		}
		for _, v := range crd.Spec.Versions {
			if v.Schema == nil || v.Schema.OpenAPIV3Schema == nil {
				continue
			}
			checkFormats(t, filepath.Base(f)+"/"+v.Name, v.Schema.OpenAPIV3Schema)
		}
	}
}

func checkFormats(t *testing.T, path string, s *apiextensionsv1.JSONSchemaProps) {
	t.Helper()
	if s == nil {
		return
	}
	if s.Format != "" {
		switch s.Type {
		case "string", "integer", "number":
		default:
			t.Errorf("%s: format %q set on type %q", path, s.Format, s.Type)
		}
	}
	for name, p := range s.Properties {
		checkFormats(t, path+"."+name, &p)
	}
	if s.Items != nil {
		checkFormats(t, path+"[]", s.Items.Schema)
		for i := range s.Items.JSONSchemas {
			checkFormats(t, path+"[]", &s.Items.JSONSchemas[i])
		}
	}
	if s.AdditionalProperties != nil {
		checkFormats(t, path+".*", s.AdditionalProperties.Schema)
	}
}
