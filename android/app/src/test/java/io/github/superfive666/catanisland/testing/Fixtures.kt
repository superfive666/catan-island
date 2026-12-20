package io.github.superfive666.catanisland.testing

import java.io.File

/** Reads contract fixtures straight from the repository (the `catan.contractsDir` system property). */
object Fixtures {
    val dir: File = File(System.getProperty("catan.contractsDir") ?: "../contracts")

    /** `contracts/examples/<name>`. */
    fun read(name: String): String = File(dir, "examples/$name").readText()

    /** `contracts/<name>` (e.g. island.json). */
    fun readContract(name: String): String = File(dir, name).readText()

    /** Every valid example file of the player API. */
    fun valid(): List<File> = File(dir, "examples").listFiles { f ->
        f.isFile && f.extension == "json" && !isAdmin(f)
    }!!.sortedBy { it.name }

    /** Every invalid example file of the player API. */
    fun invalid(): List<File> = File(dir, "examples/invalid").listFiles { f ->
        f.extension == "json" && !isAdmin(f)
    }!!.sortedBy { it.name }

    /**
     * `Admin*` examples belong to the operator console's API (/api/admin/v1, contract 1.2.0), served on a separate
     * listener the app never talks to; the admin SPA and the backend contract tests cover them.
     */
    private fun isAdmin(f: File): Boolean = f.name.startsWith("Admin")
}
