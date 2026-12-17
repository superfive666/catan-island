package io.github.superfive666.catanisland.testing

import java.io.File

/** Reads contract fixtures straight from the repository (the `catan.contractsDir` system property). */
object Fixtures {
    val dir: File = File(System.getProperty("catan.contractsDir") ?: "../contracts")

    /** `contracts/examples/<name>`. */
    fun read(name: String): String = File(dir, "examples/$name").readText()

    /** `contracts/<name>` (e.g. island.json). */
    fun readContract(name: String): String = File(dir, name).readText()

    /** Every valid example file. */
    fun valid(): List<File> = File(dir, "examples").listFiles { f ->
        f.isFile && f.extension == "json"
    }!!.sortedBy { it.name }

    /** Every invalid example file. */
    fun invalid(): List<File> = File(dir, "examples/invalid").listFiles { f ->
        f.extension == "json"
    }!!.sortedBy { it.name }
}
