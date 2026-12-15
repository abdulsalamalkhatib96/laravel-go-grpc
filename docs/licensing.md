# Dependency licensing

The proposed project license is MIT (see LICENSE). The CI license job uses pinned go-licenses v2.0.1, includes test dependencies, and fails closed on unknown or non-allowlisted licenses. It emits the versioned dependency report for review. Permissive licenses still carry notice, attribution, patent or redistribution obligations. If distributing compiled examples or vendoring dependencies, retain required notices and run go-licenses save for the shipped package set. Generated protobuf/gRPC code is derived from this repository's schema using the pinned official generators.

A license scanner is not a legal opinion. Confirm the owner authorizes the repository's MIT license before publishing a stable tag. Review scanner warnings about non-Go code and any unknown licenses rather than adding broad exclusions.
