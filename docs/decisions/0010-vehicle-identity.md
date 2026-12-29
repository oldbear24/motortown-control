# 0010 – Which vehicle is it?

**Status:** accepted, 2026-12-29 (requested by the project owner). Replaces the automatic link by vehicle ID of version 0.1.0.

Until 0.3.0, a positive vehicle ID with the same model was taken for the same vehicle, whoever drove it. That was wrong: the ID is a number in the list of
one owner, so two players can both have a number 10 ([evidence](../telemetry-protocol.md#vehicle-id)).

- A link belongs to **driver, model and number**. Every driver links a vehicle once.
- An unknown number stays unlinked, even if the driver has linked another vehicle of that model. The form suggests a vehicle of the same model.
- **Without a number** (zero or negative) the link applies to the driver and the model, as before.
- The upgrade turns existing links by ID into links of the drivers who have driven that vehicle.

It can still be wrong when a driver has a personal and a company vehicle of the same model with the same number, uses several characters, or sold a vehicle
and got its number again. Every link can be changed.
