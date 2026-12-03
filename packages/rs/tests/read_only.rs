//! Its own test binary: it sets this process's environment, which no other test
//! may race.

use ryskv12::{Env, Rysk};

/// Without a key the cli sees a blank one, never this process's.
#[test]
fn without_a_key_the_cli_sees_a_blank_one() {
    std::env::set_var("RYSK_PRIVATE_KEY", "leaked");
    let read_only = Rysk::builder(Env::Testnet, "")
        .cli_path("/usr/bin/env")
        .build()
        .unwrap();
    let out = read_only.execute(&[]).unwrap().wait_with_output().unwrap();
    let env = String::from_utf8(out.stdout).unwrap();
    assert!(env.lines().any(|l| l == "RYSK_PRIVATE_KEY="), "{env}");
}
