# Third-party notices

This project is MIT licensed; see [LICENSE](LICENSE). The following source
projects, data and artwork are included or adapted.

## SM809-Control — protocol reference

- Repository: <https://github.com/maxim4ik163/SM809-Control>
- Copyright: 2026 maxim4ik163
- Licence: MIT. The licence text is included as
  [`third_party/licenses/SM809-Control-LICENSE`](third_party/licenses/SM809-Control-LICENSE)
  in the source tree and as
  `/usr/share/licenses/solakaka-sm809pro/SM809-Control-LICENSE` in the Arch
  package

Reused/adapted portions:

- The reverse-engineered SM809 macro event encoding and firmware macro layout,
  sensor table, polling-code table, button action table, DPI/action validation,
  the LOD and hidden-command encodings, and IAP read behaviour. These are used
  where the supplied Windows USBPcap captures do not exercise the command.
- Reference packet fixtures copied into
  [`internal/sm809pro/testdata/ref.json`](internal/sm809pro/testdata/ref.json),
  and the real SM809 settings/macro dump copied into
  [`internal/sm809pro/testdata/flash`](internal/sm809pro/testdata/flash) for
  decoder tests.
- The capture-derived 18-button Windows-application packet layout, checksum and
  acknowledgement envelope, commands 1/2/3/4/6/7/8/15, input report 4 status
  layout and 0x87-byte settings layout are based on the supplied USBPcap files
  and the physical `04f3:809e` read-back, not on the reference web-driver
  layout. The two layouts are documented in
  [`docs/USB_PROTOCOL.md`](docs/USB_PROTOCOL.md).
- The base Linux project's visual language and application icon were themselves
  inherited from this project's MIT-licensed interface work. The present
  interface was substantially rewritten for the SM809 Pro.

The original reference's `web/mouse.png` (the numbered mouse diagram) is not
used. This project uses the supplied SM809 Pro product photograph described
below.

## Base Linux application

- Repository: <https://github.com/p741633/solakaka-sm809-custom-driver>
- Copyright: 2026 SM809 Control Linux port contributors
- Licence: MIT

The process architecture, local API and token authentication, GTK/WebKitGTK
shell, profile/store/backup/journal approach, KDE/KWin integration, X11 WebKit
workaround, packaging convention and parts of the interface styling started
from this Linux application. The Holtek `04d9:a09f` protocol package, its
device IDs, USBFS transport and its documentation/captures were removed and
are not part of this project's active code.

## webview_go

- Repository: <https://github.com/webview/webview_go>
- Copyright: 2017 Serge Zaitsev, 2020 webview contributors
- Licence: MIT. The licence text is included as
  [`third_party/webview_go/LICENSE`](third_party/webview_go/LICENSE) in the source
  tree and as `/usr/share/licenses/solakaka-sm809pro/webview_go-LICENSE` in the
  Arch package

A vendored copy is under `third_party/webview_go`. The only source change is
the pkg-config dependency `webkit2gtk-4.0` → `webkit2gtk-4.1`, required by the
WebKitGTK 4.1 runtime used on Arch Linux.

## SM809 Pro product photograph

The project owner supplied this image URL and requested that the image replace
the mouse picture on the Keys page:

<https://down-th.img.susercontent.com/file/cn-11134207-7ras8-m71n9rkaclfv0f.jpg>

It is bundled locally as:

- `web/assets/sm809pro.jpg` — the unmodified downloaded JPEG (1024×1024);
- `web/assets/sm809pro.png` — a transparent-background derivative made locally
  from the same image for use on both the dark and light themes.

The photograph and its derivative are **not** covered by this project's MIT
licence. All rights remain with their original owner. They are included at the
project owner's request for this application's UI; if this project is
redistributed, confirm the image's usage rights or replace it.

The SM809-family application icon (`web/icon.png`, and the hicolor sizes under
`packaging/icons/`) is retained product art from the starting Linux project and
is also not a protocol artifact; it is not claimed to be MIT-licensed artwork.

## MIT licence text

The MIT permission text in [LICENSE](LICENSE) applies to the MIT-licensed
portions above with the respective copyright holders listed in this file.
The vendored `webview_go` licence is included with its source. The
SM809-Control licence text is reproduced under
`third_party/licenses/SM809-Control-LICENSE`.
