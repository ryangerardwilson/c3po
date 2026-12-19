# Design

c3po keeps the tooling that a harnessed agent still calls: `c3po ast`, the broker wire protocol, and the sqlite schema. The launcher, sandbox, broker process, and peer commands move to k2so.

`install.sh` stops writing dispatchers so a later c3po install cannot point bare agent names back at c3po.

The harness capability folders are removed from this repository after the change is archived. k2so's spec is the harness contract.
