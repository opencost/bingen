package java

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/opencost/bingen/tests/container"
)

// containerHooksSource replaces the generated no-op ContainerHooks in the test
// output, mirroring the go migrateContainer func: when the legacy oldValue is
// set, promote it to Value.
const containerHooksSource = `package com.opencost.containerv2;

public interface ContainerHooks {
    default Container migrate(Container c, int from, int to) {
        if (c.oldValue() != 0.0) {
            return new Container(c.name(), c.children(), c.oldValue(), c.oldValue());
        }
        return c;
    }
}
`

const migrateMainSource = `import com.opencost.containerv2.Container;
import com.opencost.containerv2.ContainerDecoder;
import java.nio.file.Files;
import java.nio.file.Path;

public final class MigrateMain {
    static void check(boolean ok, String what) {
        if (!ok) {
            System.err.println("FAIL: " + what);
            System.exit(1);
        }
    }

    public static void main(String[] args) throws Exception {
        byte[] in = Files.readAllBytes(Path.of(args[0]));
        Container c = ContainerDecoder.fromBytes(in);
        check(c.name().equals("legacy"), "name=" + c.name());
        check(c.oldValue() == 42.5, "oldValue=" + c.oldValue());
        System.out.print(c.value());
    }
}
`

// TestVersioning_MigrateV1UnderV2 encodes a v1 Container in go, then decodes it
// with the java v2 codec: the field-version gate defaults the new Value to null
// and oldValue absorbs the v1 float. The generated migrate hook leaves that
// as is; a hook that promotes oldValue to Value is called with the result.
func TestVersioning_MigrateV1UnderV2(t *testing.T) {
	checkJava(t)

	cases := []struct {
		name  string
		hooks []*javaSource
		want  string
	}{
		{"generated no-op", nil, "null"},
		{"hook point fires", []*javaSource{{
			FileName: filepath.Join("com", "opencost", "containerv2", "ContainerHooks.java"),
			Source:   containerHooksSource,
		}}, "42.5"},
	}

	v1 := container.Container{Name: "legacy", Children: []string{"a", "b"}, Value: 42.5}
	v1Bytes, err := v1.MarshalBinary()
	if err != nil {
		t.Fatalf("go v1 MarshalBinary: %v", err)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			javaMain := &javaSource{FileName: "MigrateMain.java", Source: migrateMainSource}
			out := buildJavaTest(t, "containerv2", javaMain, tc.hooks...)

			if err := os.WriteFile(filepath.Join(out, "v1.bin"), v1Bytes, 0o600); err != nil {
				t.Fatalf("writing v1.bin: %v", err)
			}

			o, err := runJavaTest(t, out, javaMain.HarnessName(), "v1.bin")
			if err != nil {
				t.Fatalf("MigrateMain failed: %v\n%s", err, o)
			}
			if string(o) != tc.want {
				t.Fatalf("migrated value = %s, want %s", o, tc.want)
			}
		})
	}
}
