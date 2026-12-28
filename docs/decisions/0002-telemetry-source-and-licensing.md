# 0002 – Native `MTTM` protocol, implemented from the official document

**Status:** accepted, 2026-12-28

The game ships its own protocol reference in
`<game install>/Documentation/Telemetry/MotorTownTelemetryProtocol.md` (revision 3, protocol 1.2) together
with sample packets and expected values. It is the authority for this project.

- The document states that it grants no separate reuse license. We therefore do **not** commit the document,
  its Python example or its sample files. Our description, encoder and fixtures are original work.
- `internal/agent/decoder` has an extra test that reads the official samples from a local installation when
  one is present, and is skipped otherwise.
- MotorHub (GPL-3.0) was identified but its source is not used.
- The Forza-compatible format is detected and rejected with a hint. It carries less data and has no vehicle identity.
