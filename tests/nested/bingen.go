package nested

// A named set pins the codec version, so the Go generator test and the Java
// write stream test (which loads types at version 1) produce compatible payloads.

// @bingen:set[name=Nested,version=1]
// @bingen:generate:Tags
// @bingen:generate:MoreTags
// @bingen:generate:Attrs
// @bingen:generate:MoreAttrs
// @bingen:generate[streamable]:Grid
// @bingen:generate[streamable]:Chained
// @bingen:end
