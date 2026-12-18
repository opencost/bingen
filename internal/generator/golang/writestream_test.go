package golang

import (
	"strings"
	"testing"

	"github.com/opencost/bingen/internal/types"
)

func TestSourceFields(t *testing.T) {
	str := types.NewBasicType("", "string", types.TypeString, false, false)
	integer := types.NewBasicType("", "int", types.TypeInt, false, false)
	strs := &types.SliceType{BasicType: types.NewBasicType("", "[]string", types.TypeSlice, false, false), InnerType: str}
	counts := &types.MapType{BasicType: types.NewBasicType("", "map[string]int", types.TypeMap, false, false), KeyType: str, ValueType: integer}
	tags := &types.AliasType{BasicType: types.NewBasicType("", "Tags", types.TypeAlias, false, false), Alias: strs}
	// a type declared after the struct that uses it
	laterTags := &types.ReferenceType{
		BasicType: types.NewBasicType("", "Tags", types.TypeReference, false, false),
		Resolve:   func() types.GenType { return tags },
	}
	external := &types.ReferenceType{
		BasicType: types.NewBasicType("", "time.Time", types.TypeReference, false, false),
		Resolve:   func() types.GenType { return nil },
	}

	fields := func(nameTypes ...any) []*types.StructField {
		var fs []*types.StructField
		for i := 0; i < len(nameTypes); i += 2 {
			fs = append(fs, &types.StructField{Name: nameTypes[i].(string), Type: nameTypes[i+1].(types.GenType)})
		}
		return fs
	}

	tests := map[string]struct {
		fields  []*types.StructField
		want    []SourceField
		wantErr []string
	}{
		"plain":                        {fields: fields("Name", str), want: []SourceField{{"Name", "string"}}},
		"unexported":                   {fields: fields("oldValue", integer), want: []SourceField{{"OldValue", "int"}}},
		"slice":                        {fields: fields("Tags", strs), want: []SourceField{{"Tags", "bstream.SliceSource[string]"}}},
		"map":                          {fields: fields("Counts", counts), want: []SourceField{{"Counts", "bstream.MapSource[string, int]"}}},
		"alias of a slice":             {fields: fields("Tags", tags), want: []SourceField{{"Tags", "bstream.SliceSource[string]"}}},
		"alias declared later":         {fields: fields("Tags", laterTags), want: []SourceField{{"Tags", "bstream.SliceSource[string]"}}},
		"pointer to alias of a slice":  {fields: fields("Tags", tags.CreatePtr()), want: []SourceField{{"Tags", "*Tags"}}},
		"external type":                {fields: fields("At", external), want: []SourceField{{"At", "time.Time"}}},
		"name collision":               {fields: fields("value", str, "Value", str), wantErr: []string{"Thing", "value", "Value"}},
		"name that cannot be exported": {fields: fields("_hidden", str), wantErr: []string{"Thing", "_hidden"}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			st := &types.StructType{
				BasicType: types.NewBasicType("", "Thing", types.TypeStruct, false, false),
				Fields:    tt.fields,
			}

			got, err := sourceFields(st)
			for _, want := range tt.wantErr {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("error = %v, want it to contain %q", err, want)
				}
			}
			if tt.wantErr != nil {
				return
			}
			if err != nil {
				t.Fatalf("sourceFields: %v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("fields = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("field %d = %v, want %v", i, got[i], tt.want[i])
				}
			}
		})
	}
}
