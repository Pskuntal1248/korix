# Repository inference (`korix infer`)

Status: implemented, fake/fixture tested only. It has not built or started
any application. A ready proposal is preparation input, never proof the app
runs; the confirmed snapshot must still be built, started, probed for
readiness and exercised with a real business operation on Docker.

`korix infer <project directory>` reads a user-supplied repository and prints
an evidence-backed proposal: stack, base image, install and start argv, port,
readiness, the bounded source file snapshot, writable/data hints, compatible
fault types, and explicit questions for anything unresolved.

Rules it keeps:

- It never executes source, build, package or interpreter commands. It reads
  manifests, lockfiles, version pins, Dockerfiles and bounded source text.
- Every choice lists the exact evidence it came from. Values from framework
  defaults are marked `"certain": false` and stay owner-confirmable.
- Unresolved decisions become named questions, blocking ones make the
  proposal `"ready": false`. Inference never guesses silently.
- A repository Dockerfile is reused after inspection (FROM/EXPOSE/CMD read),
  not regenerated; missing EXPOSE or CMD becomes a blocking question.
- Secret-looking paths (.env*, *.pem, *.key, credentials, id_rsa/id_ed25519)
  are excluded from the proposed snapshot; symlinks are never followed.
- Supported stacks in this version: existing Dockerfile, Python
  (Flask/Django/FastAPI via dependency evidence), Node.js (package.json),
  Go (go.mod + main package). Anything else is a blocking stack question
  rather than a wrong guess.

The proposal feeds the existing explicit preparation route: the owner (or a
higher-level onboarding step with the owner's confirmation) turns confirmed
choices into a source-preparation spec whose digest is reviewed before any
build. Inference does not bypass that confirmation.
