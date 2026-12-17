package aliasstruct

// A named set pins the codec version, so the Go generator test and the Java
// round-trip test (which loads types at version 1) produce compatible payloads.

// @bingen:set[name=AliasStruct,version=1]
// @bingen:generate:Inner
// @bingen:generate:InnerAlias
// @bingen:generate:OuterAlias
// @bingen:generate[streamable]:Holder
// @bingen:end
