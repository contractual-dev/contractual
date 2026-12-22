-------------------------- MODULE M4Stale --------------------------
EXTENDS Naturals

\* P3 / S4 stable channel only. One package, two approved versions
\* already verified at the registry. Worker w targets stable version w.
\* 0 means no stable selection. A delay can span any other worker steps.
\* No crash, inaccessible read, prerelease, artifact upload, or outside writer.
Workers == {1, 2}
CONSTANT Conditional
VARIABLES latest, phase, seen
vars == <<latest, phase, seen>>

Init ==
    /\ latest = 0
    /\ phase = [w \in Workers |-> "ready"]
    /\ seen = [w \in Workers |-> 0]

Read(w) ==
    /\ phase[w] = "ready"
    /\ seen' = [seen EXCEPT ![w] = latest]
    /\ phase' = [phase EXCEPT ![w] = IF latest < w THEN "pending" ELSE "skipped"]
    /\ UNCHANGED latest

Submit(w) ==
    /\ phase[w] = "pending"
    /\ phase' = [phase EXCEPT ![w] = "queued"]
    /\ UNCHANGED <<latest, seen>>

\* Conditional = TRUE assumes an atomic provider-side check at commit.
\* A client-side reread cannot protect a request already in flight.
Commit(w) ==
    /\ phase[w] = "queued"
    /\ ~Conditional \/ latest = seen[w]
    /\ latest' = w
    /\ phase' = [phase EXCEPT ![w] = "written"]
    /\ UNCHANGED seen

Reject(w) ==
    /\ phase[w] = "queued"
    /\ Conditional /\ latest # seen[w]
    /\ phase' = [phase EXCEPT ![w] = "ready"]
    /\ UNCHANGED <<latest, seen>>

Done == \A w \in Workers : phase[w] \in {"written", "skipped"}
Next == \/ \E w \in Workers : Read(w) \/ Submit(w) \/ Commit(w) \/ Reject(w)
        \/ Done /\ UNCHANGED vars

Spec == Init /\ [][Next]_vars /\ WF_vars(Next)
\* Each written version remains a witness even if an older worker acts later.
S4Stable == \A w \in Workers : (phase[w] = "written") => latest >= w
\* With only these finite attempts, fair scheduling must reach the newer stable.
Completion == <>(Done /\ latest = 2)
====================================================================
