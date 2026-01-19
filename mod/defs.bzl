"""mod_library rule using map_directory with single callback for dynamic inter-action deps."""

def _compile_all_impl(
        template_ctx,
        input_directories,
        output_directories,
        additional_inputs,
        tools,
        additional_params):
    """Implementation function for map_directory - creates all compile actions.

    This single callback creates N compile actions that can depend on each other.
    Dependencies are determined by .marker files in the marker directory.
    """
    marker_dir = input_directories["markers"]
    out_dir = output_directories["outs"]
    srcc = tools["srcc"]
    srcs = additional_inputs["srcs"].to_list()

    # Build source file lookup by short_path
    src_by_path = {}
    for src in srcs:
        src_by_path[src.short_path] = src

    # First pass: parse all marker files to build dependency graph
    # Marker files are flat in the directory (map_directory flattens subdirs)
    # Format: <path-with-slashes-as-dots>.deps_<slot1>_<slot2>.marker
    # e.g., examples.app.main.deps_2_4.marker
    module_info = {}  # slot -> {src_path, dep_slots}

    for marker in marker_dir.children:
        if not marker.basename.endswith(".marker"):
            continue

        # Parse: examples.app.main.deps_2_4.marker
        name_without_marker = marker.basename[:-len(".marker")]  # examples.app.main.deps_2_4

        # Split on ".deps" to separate path from dependency info
        parts = name_without_marker.split(".deps")
        if len(parts) != 2:
            fail("Invalid marker filename: %s" % marker.basename)

        path_encoded = parts[0]  # examples.app.main
        deps_part = parts[1]  # _2_4 or empty string

        # Decode path: dots become slashes, add .src extension
        source_path = path_encoded.replace(".", "/") + ".src"

        # Parse deps
        dep_slots = []
        if deps_part and deps_part != "":
            # deps_part is like "_2_4" - split and parse
            for slot_str in deps_part.split("_"):
                if slot_str:
                    dep_slots.append(int(slot_str))

        # Find source file
        src = src_by_path.get(source_path)
        if not src:
            fail("Could not find source file for marker: %s (path: %s)" % (marker.basename, source_path))

        # Determine slot from source order
        for i, s in enumerate(srcs):
            if s.short_path == source_path:
                module_info[i] = {"src": src, "src_path": source_path, "dep_slots": dep_slots}
                break

    # Second pass: declare all output files in subdirectories matching source structure
    out_files = {}  # slot -> output file
    for slot, info in module_info.items():
        # examples/app/main.src -> examples/app/main.out
        out_path = info["src_path"].rsplit(".src", 1)[0] + ".out"
        out_files[slot] = template_ctx.declare_file(out_path, directory = out_dir)

    # Third pass: create compile actions with proper dependencies
    for slot, info in module_info.items():
        src = info["src"]
        dep_slots = info["dep_slots"]
        out_file = out_files[slot]

        # Collect dependency output files
        dep_files = [out_files[dep_slot] for dep_slot in dep_slots if dep_slot in out_files]

        # Create compilation action
        args = template_ctx.args()
        args.add("compile")
        args.add("--input", src)
        args.add("--output", out_file)

        # Pass dependency output files so compiler can incorporate their hashes
        for dep_file in dep_files:
            args.add("--dep", dep_file)

        template_ctx.run(
            inputs = [src] + dep_files,
            outputs = [out_file],
            executable = srcc,
            arguments = [args],
        )

def _mod_library_impl(ctx):
    """Implementation of mod_library rule with single map_directory approach."""
    srcs = ctx.files.srcs
    srcc = ctx.executable._srcc
    name = ctx.label.name

    if not srcs:
        return [DefaultInfo(files = depset())]

    # Single marker directory (resolver writes all dependency info here)
    marker_dir = ctx.actions.declare_directory(name + "_markers")

    # Single output directory (all compiled outputs go here)
    output_dir = ctx.actions.declare_directory(name + "_outs")

    # Pass source paths via file to avoid command-line length limits
    srcs_list_file = ctx.actions.declare_file(name + "_srcs.txt")
    ctx.actions.write(
        output = srcs_list_file,
        content = "\n".join([src.short_path for src in srcs]),
    )

    # Build resolver arguments
    resolver_args = ctx.actions.args()
    resolver_args.add("resolve")
    resolver_args.add("--srcs-file", srcs_list_file)
    resolver_args.add("--marker-dir", marker_dir.path)

    # Create the build order resolver action
    ctx.actions.run(
        mnemonic = "ModBuildOrderResolve",
        executable = srcc,
        arguments = [resolver_args],
        inputs = srcs + [srcs_list_file],
        outputs = [marker_dir],
        progress_message = "Resolving build order for %s" % ctx.label,
    )

    # Single map_directory call that creates all compile actions
    ctx.actions.map_directory(
        input_directories = {"markers": marker_dir},
        output_directories = {"outs": output_dir},
        additional_inputs = {
            "srcs": depset(srcs),
        },
        tools = {"srcc": srcc},
        additional_params = {},
        implementation = _compile_all_impl,
    )

    # Return the single output directory
    return [
        DefaultInfo(files = depset([output_dir])),
    ]

mod_library = rule(
    implementation = _mod_library_impl,
    attrs = {
        "srcs": attr.label_list(
            allow_files = [".src"],
            doc = "Source files to compile",
        ),
        "_srcc": attr.label(
            default = "//compiler:srcc",
            executable = True,
            cfg = "exec",
            doc = "The srcc compiler tool",
        ),
    },
    doc = "Compiles .src files with single map_directory for dynamic inter-action dependencies.",
)
