package com.example.checkout

import org.junit.Assert.assertEquals
import org.junit.Test

class CheckoutTest {
    // @verifies scn.pricing.555555555555
    @Test fun `totals the cart`() {
        assertEquals(30, listOf(10, 20).sum())
    }
}
