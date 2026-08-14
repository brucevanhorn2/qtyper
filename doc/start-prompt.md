This is `qtyper`, a project that presents us with a terminal window next to second window that let's you specify a time and a command line prompt.  I need to brainstorm this idea.  I want to figure out:

1) what is the best language for this?  its a very simple UI which makes me think an electron app where we steal the terminal capabilities from vs code (also an electron app), but it would also good for it to be a bit more native like golang.

2) what is a good way to do the timing?  we could put a timer in the app or we could set this to be something to use with cron.

3) i called it qtyper b/c I envisioned this simulating keystrokes in the terminal at a set time with a queue of commands, which are generally going to be prompts for claude code.  the main reason for this is an easy way to run prompts or continue commands when you run past your 5 hour window.
