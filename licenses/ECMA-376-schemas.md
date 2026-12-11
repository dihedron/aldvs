# ECMA-376 schemas (tools/xsdcheck/xsd)

The XML schemas in `tools/xsdcheck/xsd/` are the Transitional schemas of
ECMA-376, 5th edition (December 2016), Part 4
(`OfficeOpenXML-XMLSchema-Transitional.zip`), published by Ecma International
at <https://ecma-international.org/publications-and-standards/standards/ecma-376/>.
Copyright Ecma International. They are used only by the test tooling, to check
that the Word files of the docx renderer are valid; they are not part of the
program and are not embedded in it.

Changes made here:

* `wml.xsd` and `shared-math.xsd` got one added line, an `xsd:import` of the
  namespace `http://www.w3.org/XML/1998/namespace` from `xml.xsd`, so that the
  schema loads without the network.
* `xml.xsd` is not Ecma's. It is aldvs's own four-attribute stand-in
  (`lang`, `space`, `base`, `id`) for the W3C schema of the same name.

The licence terms are those of the copyright notice in the ECMA-376 documents.
They are not reproduced here: check them before redistributing these files
outside this repository.
