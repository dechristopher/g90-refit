# Security

Please report a security problem in private: open the **Security** tab of this repository and click **Report a vulnerability**. Only the maintainer can read it. Do not open a public issue for it.

These are security problems:

- The flasher page sends something to another computer, or loads something from one.
- The page or `g90fw` accepts a file that it should refuse, or writes to the bootloader.
- A release contains something else than what its commit makes. [releasing.md](../docs/releasing.md#checking-a-release) explains how to check that.
- The AES key or a part of Xiegu's firmware is in this repository, in a release, or in the output of a workflow.

Everything else is a normal [issue](https://github.com/dechristopher/g90-refit/issues/new/choose). This includes a radio that transmits when it must not. Disconnect the DC power first, and then tell us in public, so that others can read it, too.

Only the latest release gets corrections.
