# ISO 20022 schemas

The tests check every message we build against the official schema, when it is here.
The files are free, but iso20022.org does not let programs download them. Get them by
hand from https://www.iso20022.org (Message Definitions, or the Archive for older
versions) and put them here under these names:

- `pacs.008.001.08.xsd`
- `pacs.009.001.08.xsd`
- `pacs.002.001.10.xsd`
- `camt.053.001.08.xsd`
- `camt.054.001.08.xsd`

The check needs `xmllint` (Ubuntu: `libxml2-utils`). With `REQUIRE_XSD=true` (set it in
CI once the files are here) a missing file or tool fails the tests instead of skipping.
