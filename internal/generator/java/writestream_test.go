package java

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/opencost/bingen/internal/types"
	bstream "github.com/opencost/bingen/pkg/stream"
	stringtable "github.com/opencost/bingen/pkg/table"
	"github.com/opencost/bingen/tests/aliasdefault"
	"github.com/opencost/bingen/tests/aliasstruct"
	"github.com/opencost/bingen/tests/nested"
	"github.com/opencost/bingen/tests/opencost"
	"github.com/opencost/bingen/tests/streamfeed"
)

// restreamHarness returns a Java program that decodes each payload given as an
// argument, writes the decoded value with writeStream, and saves the result
// with an added ".out" extension. Decoding keeps map entries in order, so the
// output must match the payload exactly.
func restreamHarness(goPackage, typeName, writeStream string) string {
	return fmt.Sprintf(`import com.opencost.%[1]s.*;
import com.bingen.EncodingContext;
import com.bingen.MapSource;
import com.bingen.PrepassStringTableWriter;
import com.bingen.SliceSource;
import java.io.OutputStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Map;

public final class RestreamMain {
    static <T> SliceSource<T> slice(List<T> list) {
        return list == null ? null : new SliceSource<>(list.size(), list);
    }

    static <K, V> MapSource<K, V> map(Map<K, V> map) {
        return map == null ? null : new MapSource<>(map.size(), map.entrySet());
    }

    public static void main(String[] args) throws Exception {
        for (String path : args) {
            %[2]s in = %[2]sDecoder.fromBytes(Files.readAllBytes(Path.of(path)));
            try (OutputStream out = Files.newOutputStream(Path.of(path + ".out"))) {
                %[3]s
            }
        }
    }
}
`, goPackage, typeName, writeStream)
}

// assertRestreams fails unless the Java write stream reproduces each payload. The version is the
// version of any types that are not in a version set.
func assertRestreams(t *testing.T, goPackage string, version uint8, typeName, writeStream string, payloads map[string][]byte) {
	t.Helper()
	checkJava(t)

	const harnessName = "RestreamMain"
	srcDir := goSourceToDirectory(t, goPackage)
	tc, err := types.LoadTypes(srcDir, goPackage, version)
	if err != nil {
		t.Fatalf("LoadTypes: %v", err)
	}
	dir := buildJavaTestFromTypes(t, srcDir, goPackage, BaseJavaPackage, tc, &javaSource{
		FileName: harnessName,
		Source:   restreamHarness(goPackage, typeName, writeStream),
	})

	var args []string
	for name, data := range payloads {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatalf("writing %s: %v", name, err)
		}
		args = append(args, name)
	}

	if o, err := runJavaTest(t, dir, harnessName, args...); err != nil {
		t.Fatalf("%s failed: %v\n%s", harnessName, err, o)
	}

	for name, want := range payloads {
		got, err := os.ReadFile(filepath.Join(dir, name+".out"))
		if err != nil {
			t.Fatalf("reading output: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: encodings differ:\n java: %x\n go:   %x", name, got, want)
		}
	}
}

func mustMarshal(t *testing.T, v interface{ MarshalBinary() ([]byte, error) }) []byte {
	t.Helper()

	data, err := v.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}
	return data
}

func ptr[T any](v T) *T { return &v }

func TestWriteStream_BytesMatchGo(t *testing.T) {
	t.Run("collections", func(t *testing.T) {
		assertRestreams(t, "streamfeed", streamfeed.DefaultCodecVersion, "Feed", `
                FeedWriteStream.stream(out, FeedSource.builder()
                    // deliberately not in declaration order
                    .meta(map(in.meta()))
                    .count(in.count())
                    .tags(slice(in.tags()))
                    .name(in.name())
                    .build());`,
			map[string][]byte{
				"set":   mustMarshal(t, &streamfeed.Feed{Name: "n", Tags: []string{"a", "b"}, Count: 7, Meta: map[string]string{"k1": "v1", "k2": "v2"}}),
				"nil":   mustMarshal(t, &streamfeed.Feed{Name: "n"}),
				"empty": mustMarshal(t, &streamfeed.Feed{Tags: []string{}, Meta: map[string]string{}}),
			})
	})

	t.Run("aliases of structs", func(t *testing.T) {
		assertRestreams(t, "aliasstruct", 1, "Holder", `
                HolderWriteStream.stream(out, HolderSource.builder()
                    .in(in.in()).ptr(in.ptr()).list(slice(in.list())).byKey(map(in.byKey())).outer(in.outer())
                    .build());`,
			map[string][]byte{
				"set": mustMarshal(t, &aliasstruct.Holder{
					In:    aliasstruct.InnerAlias{Name: "in", Count: 1},
					Ptr:   &aliasstruct.InnerAlias{Name: "ptr", Count: 2},
					List:  []aliasstruct.InnerAlias{{Name: "a"}, {Name: "b"}},
					ByKey: map[string]aliasstruct.InnerAlias{"k": {Name: "v"}},
					Outer: aliasstruct.OuterAlias{Name: "outer"},
				}),
			})
	})

	// element types that are collections need imports that nothing else in the
	// generated code needs
	t.Run("nested collections", func(t *testing.T) {
		assertRestreams(t, "nested", 1, "Grid", `
                GridWriteStream.stream(out, GridSource.builder()
                    .cube(slice(in.cube())).index(map(in.index())).rows(slice(in.rows()))
                    .build());`,
			map[string][]byte{
				"set": mustMarshal(t, &nested.Grid{
					Cube:  [][][]int{{{1, 2}, nil}, nil},
					Index: map[string][]map[string]int{"k": {{"a": 1}, nil}},
					Rows:  []map[string][]string{{"r": {"x", "y"}}, nil},
				}),
				"nil": mustMarshal(t, &nested.Grid{}),
			})
	})

	t.Run("aliases of aliases", func(t *testing.T) {
		assertRestreams(t, "nested", 1, "Chained", `
                ChainedWriteStream.stream(out, ChainedSource.builder()
                    .tags(slice(in.tags())).attrs(map(in.attrs()))
                    .build());`,
			map[string][]byte{
				"set": mustMarshal(t, &nested.Chained{Tags: nested.MoreTags{"a", "b"}, Attrs: nested.MoreAttrs{"k": 1}}),
				"nil": mustMarshal(t, &nested.Chained{}),
			})
	})

	// ForwardHolder is declared before the collection aliases it uses, which
	// must still be provided as sources
	t.Run("aliases of collections declared later", func(t *testing.T) {
		assertRestreams(t, "aliasdefault", 1, "ForwardHolder", `
                ForwardHolderWriteStream.stream(out, ForwardHolderSource.builder()
                    .name(in.name()).age(in.age()).score(in.score()).label(in.label()).note(in.note())
                    .flag(in.flag()).on(in.on()).tags(slice(in.tags())).attrs(map(in.attrs())).ptr(in.ptr())
                    .build());`,
			map[string][]byte{
				"set": mustMarshal(t, &aliasdefault.ForwardHolder{
					Name: "n", Age: 1, Label: "label", On: true, Tags: aliasdefault.Tags{"a", "b"},
					Attrs: aliasdefault.Attrs{"k": "v"}, Ptr: aliasdefault.IntPtr(ptr(3)),
				}),
				"nil": mustMarshal(t, &aliasdefault.ForwardHolder{Name: "n"}),
			})
	})
}

// TestWriteStream_StringTableMatchesGo writes the same items in the same order
// from Go and Java. The output only matches if both collect the same strings,
// and sort them the same way.
func TestWriteStream_StringTableMatchesGo(t *testing.T) {
	const count = 200

	start := time.Date(2023, 1, 2, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	window := opencost.NewWindow(&start, &end)

	items := func(yield func(string, *opencost.Allocation) bool) {
		for i := range count {
			alloc := &opencost.Allocation{
				Name: fmt.Sprintf("alloc-%d", i),
				Properties: &opencost.AllocationProperties{
					Cluster:   "cluster-one",
					Namespace: fmt.Sprintf("namespace-%d", i%7),
					Labels:    opencost.AllocationLabels{"team": "a"},
				},
				Window:  window,
				Start:   start,
				End:     end,
				CPUCost: float64(i),
			}
			if !yield(alloc.Name, alloc) {
				return
			}
		}
	}

	table := stringtable.NewPrepassStringTableWriter()
	ctx := opencost.NewEncodingContextFromWriter(io.Discard, table)
	for name, alloc := range items {
		table.AddOrGet(name)
		if err := alloc.MarshalBinaryWithContext(ctx); err != nil {
			t.Fatalf("collecting strings: %v", err)
		}
	}
	table.AddOrGet("source")
	table.AddOrGet("careful")

	var want bytes.Buffer
	err := opencost.NewAllocationSetWriteStream(table, &want).Stream(&opencost.AllocationSetSource{
		Allocations: bstream.MapSource[string, *opencost.Allocation]{Len: count, All: items},
		FromSource:  "source",
		Window:      window,
		Warnings:    bstream.SliceSource[string]{Len: 1, All: slices.Values([]string{"careful"})},
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}

	assertRestreams(t, "opencost", opencost.DefaultCodecVersion, "AllocationSet", `
                PrepassStringTableWriter table = new PrepassStringTableWriter();
                EncodingContext ctx = EncodingContext.toStream(OutputStream.nullOutputStream(), table);
                in.allocations().forEach((name, allocation) -> {
                    table.addOrGet(name);
                    AllocationEncoder.INSTANCE.encode(allocation, ctx);
                });
                table.addOrGet(in.fromSource());
                in.warnings().forEach(table::addOrGet);

                AllocationSetWriteStream.stream(table, out, AllocationSetSource.builder()
                    .allocations(map(in.allocations()))
                    .externalKeys(map(in.externalKeys()))
                    .idleKeys(map(in.idleKeys()))
                    .fromSource(in.fromSource())
                    .window(in.window())
                    .warnings(slice(in.warnings()))
                    .errors(slice(in.errors()))
                    .build());`,
		map[string][]byte{"set": want.Bytes()})
}

// streamableStruct builds a streamable struct with a string, slice, and map.
func streamableStruct(name string, stringTable bool) types.GenType {
	stringT := types.BasicTypes[types.TypeString]
	return &types.StructType{
		BasicType: types.NewBasicType("", name, types.TypeStruct, false, false),
		Fields: []*types.StructField{
			{Name: "Name", Type: stringT},
			{Name: "List", Type: &types.SliceType{
				BasicType: types.NewBasicType("", "[]string", types.TypeSlice, false, false),
				InnerType: stringT,
			}},
			{Name: "ByKey", Type: &types.MapType{
				BasicType: types.NewBasicType("", "map[string]string", types.TypeMap, false, false),
				KeyType:   stringT,
				ValueType: stringT,
			}},
		},
		Opts: &types.GenerateTypeOpts{SetName: "Streams", SetVersion: 1, IsStreamable: true, IsGenerateStringTable: stringTable},
	}
}

const writeStreamHarness = `import com.opencost.streams.*;
import com.bingen.EncodingContext;
import com.bingen.MapSource;
import com.bingen.PrepassStringTableWriter;
import com.bingen.SliceSource;
import com.bingen.WriteBuffer;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.io.UncheckedIOException;
import java.util.Iterator;
import java.util.List;
import java.util.Map;

public final class WriteStreamMain {
    interface Action {
        void run() throws Exception;
    }

    static int failures = 0;

    static void check(String name, boolean ok) {
        System.out.println((ok ? "ok   " : "FAIL ") + name);
        if (!ok) {
            failures++;
        }
    }

    static void expect(String name, Class<? extends Throwable> want, String message, Action action) {
        try {
            action.run();
            check(name + ": no error", false);
        } catch (Throwable e) {
            check(name + ": " + e, want.isInstance(e) && String.valueOf(e.getMessage()).contains(message));
        }
    }

    // yields total strings of 100 characters, counting each as it is requested
    static final class Lines implements Iterable<String> {
        final int total;
        int requested = 0;
        Runnable onRequest = () -> { };

        Lines(int total) {
            this.total = total;
        }

        @Override
        public Iterator<String> iterator() {
            return new Iterator<>() {
                @Override
                public boolean hasNext() {
                    return requested < total;
                }

                @Override
                public String next() {
                    onRequest.run();
                    requested++;
                    return "x".repeat(100);
                }
            };
        }
    }

    static PlainSource.Builder plain() {
        return PlainSource.builder().name("n");
    }

    static PrepassStringTableWriter table(String... strings) {
        PrepassStringTableWriter table = new PrepassStringTableWriter();
        for (String s : strings) {
            table.addOrGet(s);
        }
        return table;
    }

    public static void main(String[] args) throws Exception {
        OutputStream none = OutputStream.nullOutputStream();

        // lengths
        expect("slice too short", IllegalStateException.class, "Plain.List",
            () -> PlainWriteStream.stream(none, plain().list(new SliceSource<>(3, List.of("a", "b"))).build()));
        expect("map too short", IllegalStateException.class, "Plain.ByKey",
            () -> PlainWriteStream.stream(none, plain().byKey(new MapSource<>(2, Map.of("a", "b").entrySet())).build()));
        expect("map too long", IllegalStateException.class, "Plain.ByKey",
            () -> PlainWriteStream.stream(none, plain().byKey(new MapSource<>(0, Map.of("a", "b").entrySet())).build()));
        Lines endless = new Lines(Integer.MAX_VALUE);
        expect("slice too long", IllegalStateException.class, "Plain.List",
            () -> PlainWriteStream.stream(none, plain().list(new SliceSource<>(5, endless)).build()));
        check("stops at the first extra element: " + endless.requested, endless.requested <= 6);
        expect("negative slice length", IllegalArgumentException.class, "-1", () -> new SliceSource<>(-1, List.of()));
        expect("negative map length", IllegalArgumentException.class, "-1", () -> new MapSource<>(-1, List.of()));

        // errors from the source and the destination are not hidden
        IllegalStateException broken = new IllegalStateException("broken source");
        expect("source error", IllegalStateException.class, "broken source",
            () -> PlainWriteStream.stream(none, plain().list(new SliceSource<>(1, () -> { throw broken; })).build()));
        Lines unread = new Lines(1_000_000);
        OutputStream full = new OutputStream() {
            @Override
            public void write(int b) throws IOException {
                throw new IOException("disk full");
            }
        };
        expect("write error", UncheckedIOException.class, "disk full",
            () -> PlainWriteStream.stream(full, plain().list(new SliceSource<>(unread.total, unread)).build()));
        check("write error stops the source: " + unread.requested, unread.requested < 1000);
        expect("write error on the last bytes", UncheckedIOException.class, "disk full",
            () -> PlainWriteStream.stream(full, plain().build()));

        // output keeps pace with the source
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        Lines lines = new Lines(5000);
        int[] pending = {0};
        lines.onRequest = () -> pending[0] = Math.max(pending[0], lines.requested * 102 - out.size());
        PlainWriteStream.stream(out, plain().list(new SliceSource<>(lines.total, lines)).build());
        check("at most " + pending[0] + " bytes pending", pending[0] <= 8192 + 102);
        Plain decoded = PlainDecoder.fromBytes(out.toByteArray());
        check("decodes", decoded.name().equals("n") && decoded.list().size() == 5000 && decoded.byKey() == null);

        // the stream does not own the destination
        boolean[] closed = {false};
        PlainWriteStream.stream(new ByteArrayOutputStream() {
            @Override
            public void close() {
                closed[0] = true;
            }
        }, plain().build());
        check("destination is left open", !closed[0]);

        // string tables
        TabledSource tabled = TabledSource.builder().name("n").list(new SliceSource<>(2, List.of("a", "a"))).build();
        ByteArrayOutputStream sorted = new ByteArrayOutputStream();
        TabledWriteStream.stream(table("n", "a", "a"), sorted, tabled);
        WriteBuffer want = WriteBuffer.create();
        want.writeBytes(new byte[] {'B', 'G', 'S', 'T'});
        want.writeInt(2);
        want.writeString("a"); // used twice
        want.writeString("n");
        want.writeUInt8(1); // version
        want.writeInt(1);   // "n"
        want.writeUInt8(1); // list is present
        want.writeInt(2);
        want.writeInt(0);   // "a"
        want.writeInt(0);   // "a"
        want.writeUInt8(0); // map is nil
        check("table is sorted by use", java.util.Arrays.equals(sorted.toByteArray(), want.bytes()));

        expect("uncollected string", IllegalStateException.class, "\"a\"",
            () -> TabledWriteStream.stream(table("n"), none, tabled));
        PrepassStringTableWriter used = table("n", "a", "a");
        TabledWriteStream.stream(used, none, tabled);
        expect("reused table", IllegalStateException.class, "already been written",
            () -> TabledWriteStream.stream(used, none, tabled));
        expect("null string", NullPointerException.class, "", () -> table((String) null));
        expect("null table", NullPointerException.class, "table", () -> TabledWriteStream.stream(null, none, tabled));
        expect("null source", NullPointerException.class, "source", () -> PlainWriteStream.stream(none, null));

        // a table is only valid ahead of the payload, so a streamed context has no bytes to return
        expect("toBytes on a stream", IllegalStateException.class, "stream",
            () -> EncodingContext.toStream(none, table()).toBytes());

        System.exit(failures == 0 ? 0 : 1);
    }
}
`

func TestWriteStream_Behavior(t *testing.T) {
	const harnessName = "WriteStreamMain"

	checkJava(t)

	out := buildJavaTestFromTypes(t, ".", "streams", BaseJavaPackage,
		newTypesCollectionWith(streamableStruct("Plain", false), streamableStruct("Tabled", true)),
		&javaSource{FileName: harnessName, Source: writeStreamHarness},
	)

	o, err := runJavaTest(t, out, harnessName)
	if err != nil {
		t.Fatalf("%s failed: %v\n%s", harnessName, err, o)
	}
	if strings.Contains(string(o), "FAIL") {
		t.Fatalf("%s", o)
	}
	t.Logf("%s", o)
}
