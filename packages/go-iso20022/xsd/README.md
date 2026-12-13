# ISO 20022 schemas

The tests check every message we build against the official schema. These are the files
from https://www.iso20022.org (Messages archive), unchanged; the site does not let
programs download them, so a new version is fetched by hand:

- `pacs.008.001.08.xsd`
- `pacs.009.001.08.xsd`
- `pacs.002.001.10.xsd`
- `camt.053.001.08.xsd`
- `camt.054.001.08.xsd`

The check needs `xmllint` (Ubuntu: `libxml2-utils`). With `REQUIRE_XSD=true`, as in CI,
a missing file or tool fails the tests instead of skipping.
