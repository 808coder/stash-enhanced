# Glossary

## Files

**Path**
The full, absolute location of a file or folder on disk, including all parent directories and the name itself (e.g. `/media/videos/clip.mp4`).
_Avoid_: location, file path (when the name alone is meant)

**Filename**
The last segment of a file's Path, including its extension (e.g. `clip.mp4`). Called `basename` in the GraphQL schema.
_Avoid_: basename (in user-facing text), name, title

**Sidecar file**
A file that belongs to a video and is in the same folder: a subtitle, `.nfo` file, poster or similar whose Filename is derived from the video's (e.g. `clip.en.srt` or `clip-poster.jpg` for `clip.mp4`) and whose extension is in the **Sidecar file extensions** setting. Folder-wide files such as `movie.nfo` are not Sidecar files. Funscripts have their own rules: they are deleted with the video file, or together with the Sidecar files in the File Info tab.
_Avoid_: companion file, supporting file (used for generated files), extra file

## Translation

**Translation provider**
A service that machine-translates metadata text, such as an OpenAI-compatible chat API (Ollama, LM Studio) or Azure Translator. Exactly one is active at a time.
_Avoid_: translator (for the service; `Translator` is the Go interface), engine, backend

**Language mapping**
The setting that maps a language tag (e.g. "Japanese") to a language code (e.g. `ja`). It tells translation which source language a scene's metadata is in. Tags have no language tag: their source language is detected from the script of the name, and only languages in the mapping count.
_Avoid_: language tag (for the mapping itself)

**Original metadata**
The source-language text of a translated field, kept in the scene's custom fields (`original_title`, `original_details`) so it can be restored or re-translated. See `docs/adr/0001-original-metadata-in-custom-fields.md`.
_Avoid_: source title, untranslated title

**Tag collision**
A tag's translation matches the name or alias of another tag, case-insensitively. With **Merge on collision** the tag is merged into the other tag; otherwise it is skipped.
_Avoid_: duplicate tag, conflict

## Tombstones

**Tombstone**
The record left behind for one scene that was deleted together with its file, by the user ("delete file") or by the Clean task. A frozen snapshot of the scene's identifying and descriptive data; the related studio, performers and tags are kept by name; studio and performers also keep their stash IDs, and performers their former id and gender. Only its reason can be edited. Stored in `fork_tombstones`, see `docs/adr/0002-fork-schema-outside-upstream-migrations.md`.
_Avoid_: deleted scene, history entry, blacklist

**Tombstone file**
One of the files listed under a Tombstone: its Filename, Path, quality data and fingerprints (oshash, md5, phash). Stored in `fork_tombstone_files`.
_Avoid_: deleted file

**Origin**
Why a Tombstone exists: `MANUAL` (the user deleted the scene with its file) or `CLEAN` (the Clean task removed the scene because all of its files were gone from disk). Stored and exposed in GraphQL as these enum values.
_Avoid_: source, type
