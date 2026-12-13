# welcome

A terminal greeting combines a banner, a machine snapshot and a developer quote.

## Language

**Banner**:
The configurable text above the greeting, drawn in an embedded font or wrapped as plain text.
_Avoid_: Logo

**Logo**:
The operating system artwork shown above or alongside the machine details.
_Avoid_: Banner

**Screen width**:
The width of the greeting frame in terminal cells, distinct from the number of columns available in the terminal.
_Avoid_: Character count

**Public lookup**:
A request for the location, public address or provider of the current connection. A disabled lookup has no row; an unavailable address or location has a warning row.
_Avoid_: Local address discovery

**Release asset**:
A named file attached to a published release. Its filename can differ from the version recorded inside a native package.
_Avoid_: Package version
