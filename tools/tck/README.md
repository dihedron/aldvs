# tools/tck

Checks aldvs against the AsciiDoc Language (specification `.specs/aldvs-asg.md`):

- the TCK of the language, through the adapter `aldvs asg adapt`;
- the schema of the ASG, against the output of `aldvs document parse --representation asg` for every AsciiDoc file in the directories given.

```
tools/tck/run.sh [DIR...]
```

It needs `git`, `node` and `npm`, and downloads the TCK (pinned to a commit) and the language repository. `validate.mjs` can be run alone: `node validate.mjs --aldvs ../../bin/aldvs --schema PATH/schema.json DIR...`.

The places where aldvs follows Asciidoctor, or differs, are in `docs/conformance.md`.
