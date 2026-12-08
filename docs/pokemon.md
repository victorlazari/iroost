# A Pokémon for every session

Idea and behavior from [herdr-pokemon-agents](https://github.com/mathieucroset/herdr-pokemon-agents), rebuilt around
what the panel already knows. Every session gets one of the first 151 Pokémon. Its behavior is the session's state:

| State (already tracked by the panel) | In the cards | In the browser strip |
|---|---|---|
| working (`▸▹▹`) | no mood | walks back and forth at 70 px/s, facing where it goes |
| waiting on you (`❯`) | `!` | stops under a pulsing `!` |
| finished, not looked at yet (`✱` done) | `✓` | stops under a `✓` |
| idle | no mood | strolls at 32 px/s with long pauses |
| idle for 3 minutes or more | `zZz` | lies down: `z`, `zZ`, `zZz` |

Opening the session in the viewer clears the `✓`, as it clears the `✱`.

## Choosing how it looks

The theme is on by default. Turn it on or off, or pick the look, from **`[...]`** at the start of the panel's footer
(sprites, text tags or off). The choice is kept in `~/.config/iroost/pokemon`. `IROOST_POKEMON` in your shell, when
set, wins over it:

- `sprite` (default): a sprite, 10 columns by 3 lines, beside each card (the panel is 66 columns wide, 10 more, unless
  `IROOST_PANEL_WIDTH` says otherwise). In Ghostty and kitty (not through tmux) it is a real picture: a crisp 240x144 PNG
  sent with the Kitty graphics protocol and placed with Unicode placeholders, so it sits inside the lines the panel draws.
  Elsewhere (the browser's terminal, tmux, Terminal.app) it is half blocks, six pixels tall. `IROOST_POKEMON_IMAGES=0`
  forces half blocks, `1` forces pictures where the terminal has them. A Poké Ball stands in until the art is cut. Needs `curl` and
  ImageMagick (`magick`, or ImageMagick 6's `convert`; `./install.sh` installs it with brew on macOS); without them the
  panel shows text tags.
- `text`: the mood at the end of line 2 and the Pokémon's number and name at the end of line 3. No dependency, no
  extra width.
- `off`: nothing at all.

`IROOST_POKEMON_SLEEP` (seconds, default `180`) is how long idle before it sleeps.

## Which Pokémon

The first time the panel sees a session it picks a number from a hash of the session's key, skipping the numbers in
use, and saves it in `~/.cache/iroost/pokemon/PROFILE/NAME`. The file goes with the session when it ends. To
change it, press `p` on the row (or **choose its theme** in the right-click menu): a list of the 151, type a name
or a number (`pika`, `25`), enter or click picks, and a preview shows the sprite. The browser strip shows the choice at
the panel's next refresh (at most 15 seconds).

## In a browser

While the panel is in a browser (`iroost remote on`), a strip along the bottom shows every session as its
Pokémon: 112 px tall on a computer, 84 px on a phone (between the terminal and its key bar). The name tag carries the
state color (blue working, yellow waiting, green finished, grey idle), and the one showing in the viewer is brighter.
**Click a Pokémon** and that session shows in the panel, as a click on its row does. With no sessions the strip is gone
and the terminal takes its space back. It needs the art, so it needs `curl` and ImageMagick on the computer running
the remote; until a sprite is cut that Pokémon is a Poké Ball.

How it is wired (all of it behind the gateway's identity, Origin and session checks):

- The panel's refresh writes `~/.cache/iroost/web-sessions.json` (each session's key, state, idle seconds, done
  flag and Pokémon) while the remote is on. The gateway reads it (`--state`) and serves it as `iroost-sessions`.
- The sprites are served as `iroost-pokemon/NNNN/NAME`, only for the names `walkR.gif walkL.gif idleR.gif idleL.gif
  sleep.gif meta.json`, only regular files under `~/.cache/iroost/pokemon-art`.
- A click posts `{id, key}` to `iroost-pick`. `id` is the panel's id, the last field of its terminal title (`id=N`, set
  by the panel for browser layouts). The gateway accepts it only when that panel belongs to this remote and the key is a
  session the last refresh listed, then leaves the key in `$STATE/N.follow`, which that panel's ticker already turns
  into a move of its highlight. Nothing in these endpoints starts, ends or types into a session.
- With two browsers open, a click moves only the panel of the browser that was clicked.

## The art

Sprites are [PMD SpriteCollab](https://github.com/PMDCollab/SpriteCollab) (CC BY-NC 4.0, by the PMDCollab artists),
downloaded with `curl` from raw.githubusercontent.com the first time a Pokémon is needed, at most three per refresh,
and cut with ImageMagick into `~/.cache/iroost/pokemon-art/NNNN/`: GIFs for walking and standing (each facing),
sleeping, a `meta.json` with their sizes and visible boxes, and `term.ans` / `term-sleep.ans` for the cards. Nothing
Pokémon ships in this repository, and nothing else is downloaded or sent anywhere. A failed download is tried again after
a minute. Delete `~/.cache/iroost/pokemon-art` to cut everything again.

Pokémon and all related names are trademarks of Nintendo, Creatures and GAME FREAK. This is an unofficial fan feature.


## Other mascot themes

Press `p` on a session, select a theme, then choose a character or **Shuffle**.
Birds, Cats, Space, Plants, Weather, Monsters, and Ocean each have 50 choices.
The panel remembers each session’s pick. Choose Pokémon in the same menu to
switch back. The existing text and sprite display settings also apply to the
other themes.

[Browse all 350 mascots in the interactive gallery](mascots.html).

## Petting

Press `h` on a session, or click its mascot's picture (the first ten columns of its card, in the sprite theme), and the
mascot reacts for three seconds: a bird chirps `♪`, a cat purrs `♥`, a plant sways `✿`, the weather glows `☼`, a monster
grins `☻`, the ocean bubbles `°`, space sends a comet `✦`, and a Pokémon shows a Poké Ball `◓`. The mark takes the place
of the mood at the end of the card's second line, and in the sprite theme the picture reacts too. Petting never moves
the keyboard to the viewer and starts no process: the count is one small file, `~/.cache/iroost/pet-stats/PROFILE/NAME.json`.

With `IROOST_POINTER=on`, and a terminal that reports the pointer's moves, a mascot perks up while the pointer is over it.
`IROOST_MOTION=off` keeps the mascots still (a reaction still shows, without moving).

## What a mascot shows

| Session | Mascot |
|---|---|
| working | at work, two frames, moving every 600 ms |
| waiting on you | a yellow `?`, an orange `?!` after a minute, a red `?!` after two; it asks no harder than that |
| finished, not looked at yet | celebrating |
| the agent exited | sad |
| idle past `IROOST_POKEMON_SLEEP` | asleep, `zZz` |
| its machine does not answer | asleep, whatever the last rows said |

## Wins, losses and milestones

A mascot celebrates (`★`, the picture jumps with confetti) for three seconds when:

- its session finishes a task: the same change from working to idle that raises the `✱` alert, counted once however
  many panels see it or the panel restarts (the end of the reply is kept in the counts file);
- a pull request on its folder and branch is merged. When a pull request leaves your open list, iroost asks `gh pr view`
  what became of it, once (a PR that was closed, not merged, is no win; one gh cannot answer for is asked again twice, then
  given up on).

It is sad (`…`, a tear) when a pull request on its folder and branch starts to fail its checks, once per failure.
The last list seen is kept in `~/.cache/iroost/pr-watch.json`, so repeated polls and restarts say nothing new, and the
first list a panel ever sees is only noted. A mascot with no session on that branch is not told.

The counts earn a badge, before the mood on the card (and drawn on the picture in the sprite theme): `★` at 10 pets or
10 finished tasks, `♦` at 25 tasks, `♛` (the crown) at 50 tasks.

## Your own pack

A folder `~/.config/iroost/mascots/NAME/` with a `pack.json` adds a theme after the seven built in (a pack with a
built-in `id` replaces that one and keeps its place). It shows in the `p` menu, the previews and the cards like the others;
a folder that is not valid is left out.

```json
{"id": "blobs", "title": "Blobs", "reaction_name": "jiggles", "reaction_verb": "jiggles",
 "templates": {"body": ["", "", "....pppppp", "....pppppp", "....ppeepp", "....pppppp"]},
 "characters": [{"id": 1, "name": "Plain Blob", "species": "Blob", "body": "body",
                 "palette": {"p": "#336699", "e": "#ffffff"}}]}
```

A template is up to 12 rows of up to 20 pixels, `.` empty and `p s a o e h w` the palette's colours (primary, secondary,
accent, outline, eye, highlight, warm). A character stacks its `body`, `pattern` and `detail` templates; or give it
`frames` for a state (`work`, `wait`, `idle`, ...): a list of 12x20 pixel pictures, shown in turn. Every state, the
waiting cues, the badges and the default star reaction are drawn over it. Up to 511 characters a pack and 64 packs.

The theme new sessions start with is `IROOST_MASCOT_THEME` (a pack's id, or `pokemon`), else the first line of
`~/.config/iroost/mascot-theme`, else Pokémon. A session keeps what it was given, or what `p` chose, in
`~/.cache/iroost/mascots/PROFILE/NAME.json`.
