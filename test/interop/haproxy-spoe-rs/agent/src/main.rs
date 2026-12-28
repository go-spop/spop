// SPDX-FileCopyrightText: 2026 The go-spop Maintainers
//
// SPDX-License-Identifier: MIT

//! An agent made with haproxy-spoe-rs, which answers every message by setting a variable in the transaction for each of
//! its arguments.

use haproxy_spoe::{Agent, Scope};
use tokio::net::TcpListener;

#[tokio::main]
async fn main() {
    let address = std::env::args().nth(1).expect("an address");
    let listener = TcpListener::bind(address).await.expect("listen");

    Agent::new(|req| {
        let Some(message) = req.get_message("echo") else { return };
        let args: Vec<_> = message.args().iter().map(|a| (a.name.clone(), a.value.clone())).collect();

        for (name, value) in args {
            req.set_var(Scope::Transaction, name, value);
        }
    })
    .serve(listener)
    .await
    .expect("serve");
}
